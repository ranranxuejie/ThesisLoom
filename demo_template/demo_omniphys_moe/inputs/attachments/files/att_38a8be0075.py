"""
OmniPhys-MoE: Spectral-Wavelet Operator with Learnable Spectral Viscosity.
Handles multi-scale global frequency coupling (low-frequency macro dynamics +
high-frequency fine turbulence structures) in O(N log N) complexity.
"""
import torch
import torch.nn as nn
import torch.nn.functional as F


class SpectralWaveletOperator(nn.Module):
    def __init__(
        self,
        d_model: int = 256,
        modes_x: int = 24,
        modes_y: int = 24,
        n_bands: int = 3,
        viscosity_init: float = 1e-3,
    ):
        super().__init__()
        self.d_model = d_model
        self.modes_x = modes_x
        self.modes_y = modes_y
        self.n_bands = n_bands

        scale = 1.0 / (d_model * d_model)
        # Factorized complex spectral weights along X and Y axes (reduces params by ~12x vs full 2D FNO)
        self.weights_x = nn.Parameter(scale * torch.randn(d_model, d_model, modes_x, 2))
        self.weights_y = nn.Parameter(scale * torch.randn(d_model, d_model, modes_y, 2))
        # Learnable spectral viscosity damping for high-wavenumber stability during 50-step rollouts
        self.log_viscosity = nn.Parameter(torch.full((d_model,), float(torch.log(torch.tensor(viscosity_init)))))
        # Band-wise adaptive gating (low / mid / high frequency)
        self.band_gate = nn.Sequential(
            nn.AdaptiveAvgPool2d(1),
            nn.Conv2d(d_model, d_model // 2, 1),
            nn.GELU(),
            nn.Conv2d(d_model // 2, n_bands, 1),
            nn.Softmax(dim=1),
        )
        self.local_conv = nn.Conv2d(d_model, d_model, kernel_size=3, padding=1, groups=8)
        self.norm = nn.GroupNorm(8, d_model)

    def _complex_mul_1d(self, x_ft: torch.Tensor, w: torch.Tensor) -> torch.Tensor:
        w_c = torch.view_as_complex(w)
        return torch.einsum("bix,iox->box", x_ft, w_c)

    def forward(self, x: torch.Tensor) -> torch.Tensor:
        # x: [B, C, H, W]
        B, C, H, W = x.shape
        # Factorized 1D FFT along X
        x_ft_x = torch.fft.rfft(x, dim=-2, norm="ortho")
        mx = min(self.modes_x, x_ft_x.size(-2))
        out_ft_x = torch.zeros_like(x_ft_x)
        # Apply learnable spectral viscosity exp(-nu * k^2)
        kx = torch.arange(mx, device=x.device, dtype=x.dtype)
        nu = torch.exp(self.log_viscosity).view(1, C, 1, 1)
        damp_x = torch.exp(-nu * (kx.view(1, 1, mx, 1) ** 2))
        wx = torch.view_as_complex(self.weights_x[:, :, :mx, :])
        out_ft_x[:, :, :mx, :] = torch.einsum("bixw,iox->boxw", x_ft_x[:, :, :mx, :], wx) * damp_x
        x_spec_x = torch.fft.irfft(out_ft_x, n=H, dim=-2, norm="ortho")

        # Factorized 1D FFT along Y
        x_ft_y = torch.fft.rfft(x, dim=-1, norm="ortho")
        my = min(self.modes_y, x_ft_y.size(-1))
        out_ft_y = torch.zeros_like(x_ft_y)
        ky = torch.arange(my, device=x.device, dtype=x.dtype)
        damp_y = torch.exp(-nu * (ky.view(1, 1, 1, my) ** 2))
        wy = torch.view_as_complex(self.weights_y[:, :, :my, :])
        out_ft_y[:, :, :, :my] = torch.einsum("bihy,ioy->bohy", x_ft_y[:, :, :, :my], wy) * damp_y
        x_spec_y = torch.fft.irfft(out_ft_y, n=W, dim=-1, norm="ortho")

        # Local high-frequency detail branch
        x_local = self.local_conv(x)

        # Adaptive 3-band fusion
        gates = self.band_gate(x)  # [B, 3, 1, 1]
        fused = (
            gates[:, 0:1] * x_spec_x
            + gates[:, 1:2] * x_spec_y
            + gates[:, 2:3] * x_local
        )
        return self.norm(x + fused)
