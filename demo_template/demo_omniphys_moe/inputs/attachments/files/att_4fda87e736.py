"""
Physics-Guided Sparse Mixture-of-Experts (PhysicsGuidedMoE).
Routes each spatio-temporal token to Top-K specialized physical regime experts
conditioned on BOTH learned latent features AND local PDE residual / gradient invariants
(vorticity magnitude, divergence norm, local Courant/Reynolds proxy).
"""
import torch
import torch.nn as nn
import torch.nn.functional as F


class PhysicalRegimeExpert(nn.Module):
    def __init__(self, d_model: int, hidden_mult: int = 3, dropout: float = 0.05):
        super().__init__()
        hidden = d_model * hidden_mult
        self.net = nn.Sequential(
            nn.Linear(d_model, hidden),
            nn.SiLU(),
            nn.Dropout(dropout),
            nn.Linear(hidden, d_model),
        )

    def forward(self, x: torch.Tensor) -> torch.Tensor:
        return self.net(x)


class PhysicsGuidedMoE(nn.Module):
    EXPERT_ROLES = [
        "advection_transport",
        "viscous_diffusion",
        "vorticity_cascade",
        "shock_discontinuity",
        "boundary_layer",
        "thermal_buoyancy",
        "multi_scale_coupling",
        "turbulence_closure",
    ]

    def __init__(
        self,
        d_model: int = 256,
        n_experts: int = 8,
        top_k: int = 2,
        phys_inv_dim: int = 6,
        balance_loss_weight: float = 0.02,
    ):
        super().__init__()
        self.d_model = d_model
        self.n_experts = n_experts
        self.top_k = top_k
        self.balance_loss_weight = balance_loss_weight

        # Router receives concatenated [latent_feature, physical_invariants]
        self.router = nn.Sequential(
            nn.Linear(d_model + phys_inv_dim, d_model // 2),
            nn.GELU(),
            nn.Linear(d_model // 2, n_experts),
        )
        self.noise_proj = nn.Linear(d_model + phys_inv_dim, n_experts)
        self.experts = nn.ModuleList([PhysicalRegimeExpert(d_model) for _ in range(n_experts)])

    def forward(self, x: torch.Tensor, phys_invariants: torch.Tensor):
        """
        x: [B, N, D]
        phys_invariants: [B, N, phys_inv_dim] (|grad u|, |curl u|, |div u|, |Laplacian u|, local PDE residual, Re proxy)
        Returns: (y: [B, N, D], aux_balance_loss: scalar, router_probs: [B, N, E])
        """
        B, N, D = x.shape
        router_in = torch.cat([x, phys_invariants], dim=-1)
        logits = self.router(router_in)
        if self.training:
            noise_std = F.softplus(self.noise_proj(router_in)) + 1e-4
            logits = logits + torch.randn_like(logits) * noise_std

        probs = F.softmax(logits, dim=-1)
        topk_vals, topk_idx = torch.topk(probs, k=self.top_k, dim=-1)
        topk_vals = topk_vals / (topk_vals.sum(dim=-1, keepdim=True) + 1e-9)

        # Load-balancing auxiliary loss (Switch/GShard formulation)
        importance = probs.mean(dim=(0, 1))
        load = F.one_hot(topk_idx, num_classes=self.n_experts).float().sum(dim=2).mean(dim=(0, 1)) / self.top_k
        aux_loss = self.balance_loss_weight * self.n_experts * torch.sum(importance * load)

        # Sparse expert dispatch
        out = torch.zeros_like(x)
        for e_idx, expert in enumerate(self.experts):
            mask = (topk_idx == e_idx)  # [B, N, K]
            if not mask.any():
                continue
            weights = (topk_vals * mask.float()).sum(dim=-1, keepdim=True)  # [B, N, 1]
            out = out + weights * expert(x)
        return out, aux_loss, probs
