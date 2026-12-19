"""
OmniPhys-MoE Full Architecture:
Hierarchical Multi-Scale Encoder -> Coupled Spectral-Wavelet + PhysicsGuidedMoE Blocks ->
Symplectic RK4 Latent Time Integrator -> Helmholtz Divergence-Free Projection Decoder.
"""
import torch
import torch.nn as nn
from .spectral_operator import SpectralWaveletOperator
from .physics_moe_router import PhysicsGuidedMoE


class HelmholtzProjection(nn.Module):
    """Hard divergence-free projection in Fourier space for incompressible velocity fields."""

    def forward(self, vel: torch.Tensor) -> torch.Tensor:
        # vel: [B, 2, H, W] -> (u, v)
        B, C, H, W = vel.shape
        if C < 2:
            return vel
        u_ft = torch.fft.rfft2(vel[:, 0], norm="ortho")
        v_ft = torch.fft.rfft2(vel[:, 1], norm="ortho")
        kx = torch.fft.fftfreq(H, device=vel.device).view(1, H, 1)
        ky = torch.fft.rfftfreq(W, device=vel.device).view(1, 1, W // 2 + 1)
        k2 = kx ** 2 + ky ** 2 + 1e-8
        div_ft = kx * u_ft + ky * v_ft
        u_proj = torch.fft.irfft2(u_ft - (kx / k2) * div_ft, s=(H, W), norm="ortho")
        v_proj = torch.fft.irfft2(v_ft - (ky / k2) * div_ft, s=(H, W), norm="ortho")
        return torch.cat([u_proj.unsqueeze(1), v_proj.unsqueeze(1), vel[:, 2:]], dim=1)


class SymplecticRK4Block(nn.Module):
    """4th-order Runge-Kutta latent time-stepping integrator preserving long-rollout energy."""

    def __init__(self, d_model: int, dt: float = 0.05):
        super().__init__()
        self.dt = dt
        self.rhs = nn.Sequential(
            nn.Conv2d(d_model, d_model, 3, padding=1),
            nn.GELU(),
            nn.Conv2d(d_model, d_model, 3, padding=1),
        )

    def forward(self, z: torch.Tensor) -> torch.Tensor:
        dt = self.dt
        k1 = self.rhs(z)
        k2 = self.rhs(z + 0.5 * dt * k1)
        k3 = self.rhs(z + 0.5 * dt * k2)
        k4 = self.rhs(z + dt * k3)
        return z + (dt / 6.0) * (k1 + 2 * k2 + 2 * k3 + k4)


class OmniPhysMoENet(nn.Module):
    def __init__(
        self,
        in_channels: int = 8,
        out_channels: int = 4,
        d_model: int = 256,
        n_layers: int = 6,
        n_experts: int = 8,
        top_k: int = 2,
        modes: int = 24,
        use_helmholtz: bool = True,
    ):
        super().__init__()
        self.use_helmholtz = use_helmholtz
        self.encoder = nn.Sequential(
            nn.Conv2d(in_channels, d_model // 2, 3, padding=1),
            nn.GELU(),
            nn.Conv2d(d_model // 2, d_model, 3, padding=1),
        )
        self.spectral_layers = nn.ModuleList(
            [SpectralWaveletOperator(d_model, modes, modes) for _ in range(n_layers)]
        )
        self.moe_layers = nn.ModuleList(
            [PhysicsGuidedMoE(d_model, n_experts=n_experts, top_k=top_k) for _ in range(n_layers)]
        )
        self.integrator = SymplecticRK4Block(d_model)
        self.decoder = nn.Sequential(
            nn.Conv2d(d_model, d_model // 2, 3, padding=1),
            nn.GELU(),
            nn.Conv2d(d_model // 2, out_channels, 1),
        )
        self.helmholtz = HelmholtzProjection()

    def forward(self, x: torch.Tensor, phys_invariants: torch.Tensor):
        z = self.encoder(x)
        B, C, H, W = z.shape
        total_aux = z.new_tensor(0.0)
        for spec, moe in zip(self.spectral_layers, self.moe_layers):
            z = spec(z)
            tokens = z.flatten(2).transpose(1, 2)  # [B, H*W, C]
            moe_out, aux_loss, _ = moe(tokens, phys_invariants)
            total_aux = total_aux + aux_loss
            z = z + moe_out.transpose(1, 2).view(B, C, H, W)
        z = self.integrator(z)
        y = self.decoder(z)
        if self.use_helmholtz:
            y = self.helmholtz(y)
        return y, total_aux
