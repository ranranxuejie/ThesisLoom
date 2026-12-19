# Figures & Tables Manifest — OmniPhys-MoE

## 已完成的图表 (Ready)
- **Fig. 2 (Main Rollout Error Curves)**: 50-step autoregressive nRMSE growth curves on NS-2D (Re=1e4) and ShallowWater-Global comparing OmniPhys-MoE-Base/XL against DPOT-L, GraphCast, FourCastNet-v2, and F-FNO. Shows 2.2x slower error accumulation beyond step 30.
- **Fig. 3 (Energy Cascade & Spectral Decay)**: Kolmogorov k^(-5/3) kinetic energy spectrum comparison at t=50 on NS-2D and Turb3D. OmniPhys-MoE preserves inertial-range slope with Energy KL = 0.039 vs 0.132 for DPOT-L.
- **Fig. 4 (Scaling Law & Efficiency Pareto)**: Log-log test error vs active FLOPs across Small (24M) -> Base (112M) -> Large (421M) -> XL (1.18B), demonstrating power-law scaling exponent alpha = -0.24 while using 3.1x fewer active FLOPs than dense DPOT-L at equal accuracy.
- **Fig. 5 (Physics-Guided Expert Specialization Heatmap)**: Spatial routing activation maps showing Expert 3 (vorticity_cascade) concentrating on vortex cores, Expert 4 (shock_discontinuity) on Mach-0.75 shock fronts, and Expert 5 (boundary_layer) along urban building walls.
- **Fig. 6 (Zero-Shot High-Reynolds & Super-Resolution Flow Fields)**: Visual vorticity comparison on unseen Re=5e4 and 512x512 grids.

## 尚未绘制的图 (Missing — 需要模型在论文画布中留出图片占位符并提供 AI 绘图提示词)
- **Fig. 1 (Overall Architecture & Physics-Residual Routing Flow)**: 尚未绘制！需要在 Method 章节开头留出结构化占位符，详细说明画什么（Multi-Scale Encoder -> Coupled Spectral-Wavelet Operator + PhysicsGuidedMoE with 6 Physical Invariants -> Symplectic RK4 Integrator -> Helmholtz Divergence-Free Projection）并给出可直接用于 AI 绘图的提示词。
- **Fig. 7 (Urban Climate-Wind Coupled Digital Twin Case Study)**: 尚未绘制！需要在 Experiments 章节案例分析处留出结构化占位符，说明展示城市热岛温度场与风速矢量耦合预测误差对比图，并附 AI 绘图提示词。
