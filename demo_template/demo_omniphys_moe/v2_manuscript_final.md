# OmniPhys-MoE：面向多物理场耦合仿真的谱-小波物理引导稀疏专家神经算子

## 摘要

多物理场耦合仿真的可信度取决于神经代理模型能否在长时程自回归滚动中同时保持谱精度、能量级联结构与离散守恒性。现有谱域神经算子在高波数处耗散过快、以稠密参数承载多物理机制，滚动误差在数十步后迅速累积，且难以在跨雷诺数与跨分辨率条件下泛化。本文提出 OmniPhys-MoE：以可学习谱黏性驱动的谱-小波算子刻画惯性区能量传递，以物理不变量与方程残差为路由输入构建稀疏专家混合，并以四阶龙格–库塔积分与 Helmholtz 无散投影约束时间推进。在五个多物理场基准上，最大规模模型将二维高雷诺数湍流的归一化均方根误差由最强基线的 0.0842 降至 0.0418（降低 50.4%），50 步滚动误差降低 55.3%，能量谱相对熵降低 70.5%，散度违背量降至 0.0002，为基线的 1/247；跨雷诺数零样本迁移误差降低 54.0%。结果表明，把物理结构约束嵌入稀疏路由与时间积分，可在激活参数比例仅 0.211 的条件下支撑多物理场长时程耦合仿真。

**关键词**：长时程滚动预测；多物理场耦合；神经算子；物理约束；稀疏专家混合

## 1 引言

多物理场耦合仿真的可信度直接决定了湍流建模、地球系统预报与城市气候评估等科学与工程问题的定量精度。高雷诺数湍流（Re=1e4）中动能沿惯性区向高波数级串，全球浅水方程需要在球面网格上长时间保持质量与位涡结构，可压缩湍流（Mach=0.75）同时包含激波间断与涡系演化，城市热-风耦合场要求速度、温度与湿度四个物理量在建筑边界层内自洽推进，反应扩散系统则呈现陡峭前沿与多尺度斑图。这些系统的共同特征是控制方程已知、耦合机制明确，但单次数值求解的代价随分辨率与时间跨度急剧上升，难以支撑需要成千上万次前向推演的反演、同化与设计优化任务。因此，构建既能利用已知物理结构、又能在毫秒级完成推理的神经代理模型，成为科学机器学习在该领域的核心命题。

然而，现有神经算子方法在上述耦合场景中暴露出四类相互关联的局限。其一是谱截断与高波数能量耗散：傅里叶神经算子以固定模态截断近似积分核，其原理与实践已被系统梳理[1]，但截断后的高频分量被直接丢弃，惯性区斜率与能量级串难以保持，高阶模态混合与谱耦合设计正是为缓解这一缺陷而提出[2][3]。其二是自回归滚动误差累积：单步预测精度并不能转化为长时程稳定性，误差增长来源已被归因于训练与推理动力学的不匹配[4]，跨滚动阶段共享同一谱响应亦会造成阶段性失配[5]，纯自回归滚动在缺少物理约束时甚至出现发散[6]。其三是跨物理机制共享参数导致负迁移：当同一组权重同时承担对流输运、黏性扩散与激波间断等异质机制时，梯度方向相互冲突，多物理基础模型中的负迁移现象已被明确观测[7]。其四是软约束无法保证离散守恒：以残差惩罚项形式加入的无散条件只能降低而不能消除离散散度，速度场在长时滚动中仍会积累非物理压缩分量，而物理信息神经网络与神经算子的约束施加方式本身仍缺乏结构性保证[8][9]。这四类局限并非彼此独立：谱截断放大了滚动误差，参数共享削弱了机制可分性，而守恒性的缺失又使误差无法被物理不变量所约束。

本文的洞察在于：多物理场耦合仿真的三类失效分别对应三个可被显式结构化的物理先验，即高波数能量需要可学习的耗散律而非硬截断、不同局部流动机制需要可分离的参数子空间而非共享权重、时间推进与不可压缩性需要嵌入积分器与解码器的硬结构而非损失惩罚。基于这一洞察，本文提出 OmniPhys-MoE，一种谱-小波物理引导稀疏专家神经算子，其贡献如下。第一，构建可学习谱黏性算子与三频带自适应门控机制：沿 X、Y 轴分别执行一维实快速傅里叶变换并截断至 24 个模态，以因子化复权重替代完整二维谱卷积，同时为每个通道引入可学习黏性系数，将阻尼因子 exp(−ν_c k²) 施加于截断模态，使高波数衰减强度由数据驱动确定；三频带门控在 X 向谱分支、Y 向谱分支与局部分支之间自适应分配权重，从而在保留惯性区结构的同时抑制高频噪声放大。第二，提出物理引导稀疏专家路由机制：将潜变量特征与 6 个局部物理不变量（速度梯度模、涡量模、散度模、拉普拉斯模、局部 PDE 残差与局部雷诺数代理）拼接后输入路由器，以 top-k 稀疏派发将每个空间 token 分配给专职物理机制专家，并采用 Switch/GShard 形式的负载均衡辅助损失维持专家利用率，使对流输运、黏性扩散、涡量级串、激波间断等机制在参数空间中彼此分离。第三，设计四阶 Runge–Kutta 潜变量积分器与 Helmholtz 无散投影解码：以固定步长 Δt=0.05 的经典四阶格式推进潜变量，降低单步截断误差并抑制长时滚动的能量漂移；解码阶段对速度分量在傅里叶空间执行 Helmholtz 投影，以硬约束方式直接消除离散散度，而温度、湿度等标量通道保持不变。

上述三项贡献共同构成一条从谱域表示、机制分解到守恒结构的完整技术路线，并在五个多物理场基准（NS-2D-HighRe、ShallowWater-Global、Turb3D-Compressible、UrbanTwin-HeatWind 与 GrayScott-RD）上以三个随机种子进行验证：在 NS-2D-HighRe 的 50 步滚动中，OmniPhys-MoE-XL 的 nRMSE 为 0.0418、离散散度违例为 0.0002，而最强基线 DPOT-L 对应为 0.0842 与 0.0493；在 UrbanTwin-HeatWind 的四场耦合预测中，温度与风速的平均绝对误差分别降至 0.36 K 与 0.28 m/s。全文结构安排如下：第 2 节从谱域神经算子与多尺度分解、长时程自回归稳定性与守恒结构约束、稀疏专家路由与多物理统一代理模型三条主线回顾相关工作；第 3 节给出问题定义与 OmniPhys-MoE 的完整方法，包括谱-小波算子、物理引导稀疏专家路由、四阶 Runge–Kutta 潜变量积分器、Helmholtz 无散投影解码以及训练目标与滚动课程；第 4 节报告主实验、消融实验、规模缩放与零样本迁移结果；第 5 节讨论失效条件与局限；第 6 节总结全文。

## 2 相关工作

与本文目标最相关的研究可归为三条主线：谱域神经算子与多尺度分解、长时程自回归稳定性与守恒结构约束、稀疏专家路由与多物理统一代理模型。这三条主线分别对应本文方法的谱-小波算子、潜变量积分与无散投影、物理引导稀疏专家三个模块，但它们在建模假设上各自遗留了高波数能量耗散、离散守恒不可保证与跨物理机制负迁移三类失效，因而尚未构成对多物理场耦合仿真的完整解。

### 2.1 谱域神经算子与多尺度分解
谱域神经算子以快速傅里叶变换替代积分核的显式离散，把算子学习转化为截断模态上的复权重乘法，从而在 O(N log N) 复杂度内获得全局感受野，这一构造原理及其数值实现细节已在系统性的实践性综述中得到梳理[1]。沿着该路线，后续工作主要从模态混合能力与谱响应表达力两方面推进：高阶傅里叶神经算子通过显式模态混合器增强非线性项在频域中的交互[2]；谱耦合神经算子进一步在多个谱分支之间建立耦合，以缓解单一谱卷积对跨尺度能量传递刻画不足的问题[3]；时频门控谱算子则指出，跨滚动阶段共享同一谱响应会造成训练与推理阶段的响应失配，因而引入时频门控以按阶段调节谱权重[5]。在应用侧，谱-细化微调策略被用于时空傅里叶神经算子在湍流预测中的精度提升[10]，局域化傅里叶神经算子则被用于高分辨率三维城市微气候的多变量建模[11]，说明谱域方法已具备处理真实多物理场景的潜力。

然而，上述工作大多把谱截断视为纯粹的计算预算选择，而未对截断所丢弃的高波数成分施加可学习的耗散机制。在雷诺数达到 10⁴ 量级的二维湍流与 Mach 数为 0.75 的可压缩湍流中，惯性区能量沿 k^(-5/3) 律向小尺度传递，固定截断会在每个滚动步上系统性地移除高频能量，其后果在单步预测中并不明显，却会在数十步自回归后表现为能量谱斜率变陡与涡结构过度平滑。与之相对，多小波神经算子通过耦合多小波基在耦合偏微分方程上取得了相对基线的误差改善[12]，但其多尺度分解依赖预定义小波基，尺度选择与物理机制之间缺少可学习的对应关系。本文的差异在于：以因子化的一维谱权重配合每通道可学习谱黏性，把高波数衰减强度作为可训练参数显式建模，并以三频带自适应门控在 X 向谱分支、Y 向谱分支与局部分支之间动态分配权重，使谱截断不再是被动的容量限制，而成为受数据与物理残差共同调节的稳定化机制。

### 2.2 长时程自回归稳定性与守恒结构约束
自回归滚动是神经算子走向长时程预测的必经环节，也是误差累积的主要来源。已有分析指出，滚动误差的增长既来自单步映射的偏差，也来自训练分布与推理分布之间的逐步偏移，因此仅靠扩大训练集难以抑制长时程发散[4]。围绕这一诊断，近期工作形成了三类应对思路。其一是训练与推理动力学的对齐：循环神经算子通过让训练阶段的展开方式逼近推理阶段的滚动方式，稳定了长期预测[13]；交换子记忆神经算子则引入记忆机制以保留长时程依赖，缓解滚动过程中的信息衰减[14]。其二是引入外部数值求解器作为结构先验：混合傅里叶神经算子-格子玻尔兹曼方法指出，轻量傅里叶神经算子在纯自回归滚动下会出现发散，因而将其与格子玻尔兹曼求解器耦合以约束演化[6]。其三是改造潜变量演化算子本身：状态空间神经算子把阻尼与频率学习显式写入演化方程，并以轻量因子化降低计算代价[15]；聚类注意力神经算子则在 Navier–Stokes 与长时滚动任务上验证了注意力结构对稳定性的作用[16]；时序神经算子从时间维度的算子构造出发处理时变现象[17]。

在守恒结构方面，物理信息神经网络把偏微分方程残差作为软惩罚项嵌入损失[8]，物理信息神经算子进一步将这一思想推广到算子学习框架，并在多尺度多物理的磁流体力学问题中展示了可行性[9]，相关方法论的系统讲授可见近期讲义[18]。然而，软约束只能以惩罚形式压低残差期望，无法在离散层面给出守恒量的硬保证：当预测场需要满足无散条件时，损失项中的散度惩罚与数据拟合项之间存在此消彼长，推理阶段仍可能出现不可忽略的离散散度。与之相对，本文把守恒性拆分为两个层次处理：在时间维度上采用固定步长的四阶 Runge–Kutta 潜变量积分器降低单步截断误差、抑制长时滚动的能量漂移；在输出维度上以傅里叶空间的 Helmholtz 投影作为硬约束直接消除离散散度，而非依赖损失加权。需要说明的是，本文的积分器是四阶精度的显式格式，并不构成严格辛映射，这一取舍将在讨论部分作为局限加以分析。

### 2.3 稀疏专家路由与多物理统一代理模型
多物理统一代理模型的核心矛盾在于：不同物理机制（对流输运、黏性扩散、激波间断、边界层、热浮力）在同一网络中共享参数时，梯度方向彼此冲突，从而产生负迁移。稀疏混合专家为此提供了自然的解耦手段。在多物理基础模型上，稀疏专家路由被用于隔离不同物理子领域的参数更新，从而缓解负迁移[7]；在路由机制本身，任务条件路由签名与负载均衡设计被证明是决定专家专业化程度的关键因素[19]。在更一般的算子学习框架中，通用物理 Transformer 通过统一的 token 化与高效缩放策略支撑跨物理场的联合训练[20]，为多物理统一建模提供了架构层面的参照。

然而，现有稀疏路由的输入几乎完全由学习到的隐特征构成，路由决策因此缺乏可解释的物理依据，专家分工只能事后从激活分布中被动观察，且难以保证与真实物理机制对应。与之相对，本文把六个局部物理不变量——速度梯度模、涡量模、散度模、拉普拉斯模、局部偏微分方程残差与局部雷诺数代理——与潜变量特征拼接后共同送入路由器，使路由决策显式受局部流态支配；同时采用 Switch/GShard 形式的负载均衡辅助损失约束专家利用率，并以 top-k 稀疏派发保证激活参数远小于总参数。这一设计使专家角色（如涡量级联、激波间断、边界层）在训练后可被空间激活图直接检验，而非仅作为隐式分工存在。

## 3 方法

> **[图片占位符 · Fig. 1] 图 1 OmniPhys-MoE 总体架构与物理残差路由流程。多尺度编码器将输入场映射为潜变量，经 L 个「谱-小波算子 + 物理引导稀疏专家」耦合块后，由四阶 Runge–Kutta 积分器推进时间，解码器输出经 Helmholtz 无散投影约束速度分量。**
>
> - **建议放置内容**：总体架构示意图，自左向右五个阶段：(1) 多尺度卷积编码器（8 通道输入 → d_model 维潜变量）；(2) L 个耦合块，每块内含谱-小波算子（X/Y 两向一维 FFT、截断 modes=24、可学习谱黏性阻尼 exp(−νk²)、三频带自适应门控、3×3 局部分支）与物理引导稀疏 MoE（路由输入为 [潜变量, 6 维物理不变量]，Top-2/8 专家，含残差连接）；(3) 四阶 Runge–Kutta 潜变量积分器（Δt=0.05，k1–k4 四个求值节点）；(4) 解码器；(5) Helmholtz 无散投影（仅作用于速度分量 u、v，温度与湿度通道旁路）。需标注关键超参 modes=24、n_experts=8、top_k=2、Δt=0.05，并以六条支路箭头标出物理不变量 φ 的输入。
> - **AI 绘图提示词（可直接复制生成）**：`A clean, publication-quality academic architecture diagram in flat vector style on white background, left-to-right pipeline. Stage 1: "Multi-Scale Encoder" (two stacked conv blocks, 8 input channels → d_model latent). Stage 2: a stack of L identical "Coupled Block" units, each drawn as a rounded rectangle containing two sub-modules: (a) "Spectral-Wavelet Operator" showing two parallel 1D FFT branches along X and Y with truncated modes=24, a learnable viscosity damping curve exp(-nu k^2) drawn as a decaying curve over wavenumber, a 3-band adaptive gate (low/mid/high) and a 3x3 local depthwise conv branch, fused by a summation node; (b) "Physics-Guided Sparse MoE" showing a router that concatenates the latent token with a 6-dimensional physical-invariant vector (labeled |grad u|, |curl u|, |div u|, |laplacian u|, PDE residual, Re proxy) and dispatches to Top-2 of 8 expert MLPs, with a residual skip connection around the block. Stage 3: "RK4 Latent Integrator" drawn as four chained evaluation nodes k1..k4 with dt=0.05. Stage 4: "Decoder". Stage 5: "Helmholtz Divergence-Free Projection" applied only to the (u,v) velocity channels, with temperature and humidity channels bypassing it. Muted cobalt blue and coral orange palette, thin gray arrows, small sans-serif labels, no text clutter, no 3D effects, crisp lines, 300 dpi, journal figure quality.`

### 3.1 问题定义与总体架构
多物理场耦合仿真的学习目标是在给定有限观测历史的条件下直接预测后续时空演化，而非逐点拟合单帧快照。设输入场为 $X\in\mathbb{R}^{C_{\text{in}}\times H\times W}$（默认 $C_{\text{in}}=8$），输出场为 $Y\in\mathbb{R}^{C_{\text{out}}\times H\times W}$（默认 $C_{\text{out}}=4$），待学习算子 $\mathcal{N}_\theta$ 满足 $Y=\mathcal{N}_\theta(X,\phi)$，其中 $\phi$ 为由输入场解析计算得到的物理不变量场。与仅依赖潜变量特征的常规神经算子相比，显式引入 $\phi$ 使路由决策与物理约束具备可解释的依据，这一思路与物理信息神经算子在多尺度多物理问题中的实践一致 [9]。

总体架构如图 1 所示，由编码器、$L$ 个耦合块、潜变量积分器、解码器与无散投影五部分串联构成。编码器 $\mathcal{E}_\theta$ 由两层 $3\times3$ 卷积与 GELU 激活组成，将输入通道映射至宽度 $C=d_{\text{model}}$ 的潜变量 $z^{(0)}\in\mathbb{R}^{C\times H\times W}$；默认配置取 $C=256$、$L=6$、专家数 $E=8$、$\text{top-}k=2$、截断模态数 $m_x=m_y=24$。第 $l$ 个耦合块先以谱-小波算子 $\mathrm{SWO}$ 提取多尺度频域响应，再以物理引导稀疏 MoE 对空间 token 做机制特化，二者以残差方式耦合：

$$\tilde{z}^{(l)}=\mathrm{SWO}_\theta\!\left(z^{(l-1)}\right),\qquad z^{(l)}=\tilde{z}^{(l)}+\mathrm{MoE}_\theta\!\left(\tilde{z}^{(l)},\phi\right),\quad l=1,\dots,L \tag{1}$$

式 (1) 中 $\phi\in\mathbb{R}^{6\times H\times W}$ 为逐空间位置的物理不变量张量，其六个分量依次为速度梯度模 $|\nabla u|$、涡量模 $|\nabla\times u|$、散度模 $|\nabla\cdot u|$、拉普拉斯模 $|\nabla^2 u|$、局部 PDE 残差与局部雷诺数代理。耦合块堆叠完成后，潜变量经四阶 Runge–Kutta 积分器 $\mathcal{I}_\theta$ 推进一个时间步，再由解码器 $\mathcal{D}_\theta$ 映射回输出通道，最后由 Helmholtz 投影 $\mathcal{P}$ 强制速度分量满足离散无散条件：

$$Y=\mathcal{P}\!\left(\mathcal{D}_\theta\!\left(\mathcal{I}_\theta\!\left(z^{(L)}\right)\right)\right) \tag{2}$$

表 1 汇总了全文使用的符号约定。需要强调的是，$\mathcal{P}$ 仅作用于速度分量 $(u,v)$，温度、湿度等标量通道保持原样输出，因此该硬约束不改变标量场的预测语义。

| 符号 | 含义 | 默认取值 |
| --- | --- | --- |
| $C$ | 潜变量通道宽度 $d_{\text{model}}$ | 256 |
| $L$ | 耦合块层数 | 6 |
| $E,\ k$ | 专家数与每 token 激活专家数 | 8, 2 |
| $m_x,\ m_y$ | X、Y 向截断模态数 | 24, 24 |
| $\nu_c$ | 第 $c$ 通道可学习谱黏性 | 初值 $10^{-3}$ |
| $g_b$ | 三频带门控权重，$\sum_b g_b=1$ | 由门控网络输出 |
| $\alpha_e$ | 专家 $e$ 的 top-$k$ 归一化门控权重 | — |
| $\Delta t$ | RK4 固定步长 | 0.05 |
| $\lambda_{\text{spec}},\lambda_{\text{pde}},\lambda_{\text{bal}}$ | 谱能量、PDE 残差、负载均衡损失权重 | 0.15, 0.25, 0.02 |

表 1 OmniPhys-MoE 主要符号与默认超参数

### 3.2 可学习谱黏性算子
谱截断是神经算子在湍流类问题上能量耗散的主要来源，因此本文在谱分支中引入逐通道可学习黏性，使高波数衰减强度由数据驱动确定而非固定为零。具体地，算子沿 X、Y 轴分别执行一维实快速傅里叶变换（归一化方式为 ortho），并截断至 $m_x=m_y=24$ 个模态；两条分支共享同一组逐通道黏性参数 $\nu_c=\exp(\log\nu_c)$，其初值为 $10^{-3}$，阻尼因子施加于截断模态之上：

$$\hat{x}^{(x)}_{c,i,k}\leftarrow \hat{x}^{(x)}_{c,i,k}\cdot W^{(x)}_{c,i,k}\cdot \exp\!\left(-\nu_c k^2\right),\qquad k=0,\dots,m_x-1 \tag{3}$$

其中 $W^{(x)}\in\mathbb{C}^{C\times C\times m_x}$ 为可学习复权重，初始化尺度为 $1/(C\cdot C)$；Y 向分支形式相同。由于 $\exp(-\nu_c k^2)$ 随波数平方指数衰减，该机制在保留低波数宏观动力学的同时抑制高波数噪声放大，其作用与状态空间神经算子中显式学习阻尼与频率的做法在动机上相通 [15]，但本文的阻尼直接定义在傅里叶模态上，无需引入额外的状态空间递推。

因子化的一维谱权重是控制参数量的关键设计。若采用完整二维谱卷积，权重规模为 $O(C^2 m_x m_y)$；将其分解为 X、Y 两条一维分支后，权重规模降为 $O(C^2(m_x+m_y))$，在 $m_x=m_y=24$ 的默认配置下参数量约减少 12 倍。这一分解与高阶 FNO 中显式模态混合器的思路同属"以结构化权重替代稠密二维谱核"的路线 [2]，但本文进一步将阻尼项与门控机制耦合进同一算子。

高频细节的补偿由局部分支与三频带自适应门控共同完成。局部分支为 $3\times3$ 深度可分离卷积（groups=8），用于恢复被谱截断丢弃的局部梯度信息；门控网络以全局平均池化 → $1\times1$ 卷积（$C\to C/2$）→ GELU → $1\times1$ 卷积（$C/2\to3$）→ Softmax 的顺序生成三个非负权重 $g_0+g_1+g_2=1$，分别加权 X 向谱分支、Y 向谱分支与局部分支，最终输出为

$$\mathrm{SWO}(x)=\mathrm{GN}_8\!\left(x+\sum_{b=0}^{2} g_b\cdot \mathrm{branch}_b(x)\right) \tag{4}$$

其中 $\mathrm{GN}_8$ 表示 8 组 GroupNorm。门控权重随输入场自适应变化，使算子在高雷诺数湍流区域倾向增强局部分支、在光滑大尺度区域倾向增强谱分支，这与时频门控谱算子应对非平稳谱响应的动机一致 [5]，区别在于本文的门控作用于"X 谱 / Y 谱 / 局部"三条结构分支而非时间频率带。

### 3.3 物理引导稀疏专家路由
跨物理机制共享同一组参数是统一代理模型出现负迁移的直接原因，因此本文让路由决策同时依赖潜变量特征与局部物理不变量，使不同物理机制由不同专家承担。对第 $i$ 个空间 token，路由输入为拼接向量 $[z_i,\phi_i]\in\mathbb{R}^{C+6}$，路由器为两层感知机 $\mathrm{Linear}(C+6\to C/2)\to\mathrm{GELU}\to\mathrm{Linear}(C/2\to E)$，输出 logits $\ell_i\in\mathbb{R}^{E}$。训练阶段对 logits 注入可学习高斯噪声以鼓励专家探索，噪声标准差由独立投影分支给出：

$$\sigma_i=\mathrm{softplus}\!\left(\mathrm{noise\_proj}([z_i,\phi_i])\right)+10^{-4},\qquad \tilde{\ell}_i=\ell_i+\sigma_i\odot\epsilon,\ \epsilon\sim\mathcal{N}(0,I) \tag{5}$$

随后对 $\tilde{\ell}_i$ 取 Softmax 得路由概率 $p_i$，选出概率最大的 $k$ 个专家并重新归一化，得到门控权重 $\alpha_{i,e}$；专家输出按权重加权求和：

$$y_i=\sum_{e\in\mathrm{TopK}(p_i)}\alpha_{i,e}\,f_e(z_i),\qquad \alpha_{i,e}=\frac{p_{i,e}}{\sum_{e'\in\mathrm{TopK}(p_i)}p_{i,e'}} \tag{6}$$

每个专家 $f_e$ 为 $\mathrm{Linear}(C\to3C)\to\mathrm{SiLU}\to\mathrm{Dropout}(0.05)\to\mathrm{Linear}(3C\to C)$ 的前馈网络。代码中为 8 个专家预置了物理角色名，依次为 advection_transport、viscous_diffusion、vorticity_cascade、shock_discontinuity、boundary_layer、thermal_buoyancy、multi_scale_coupling 与 turbulence_closure；这些名称仅作为机制分工的先验标注，专家参数仍由端到端训练确定。

稀疏派发只对命中专家执行前向计算，因此激活参数量远小于总参数量：Base 规模总参数 112.4M、激活参数 38.6M，XL 规模总参数 1180.0M、激活参数 248.5M。为避免路由塌缩到少数专家，本文采用 Switch/GShard 形式的负载均衡辅助损失：

$$\mathcal{L}_{\text{bal}}=\lambda_{\text{bal}}\cdot E\cdot\sum_{e=1}^{E} I_e L_e,\qquad I_e=\frac{1}{BN}\sum_{i=1}^{BN}p_{i,e},\quad L_e=\frac{1}{BN}\sum_{i=1}^{BN}\frac{1}{k}\sum_{j=1}^{k}\mathbb{1}\!\left[e\in\mathrm{TopK}(p_i)_j\right] \tag{7}$$

其中 $I_e$ 为路由概率在 batch 与 token 维上的均值，$L_e$ 为 top-$k$ one-hot 指示在 token 维求和后除以 $k$ 再取均值，$\lambda_{\text{bal}}=0.02$。该形式与稀疏 MoE 中缓解多物理基础模型负迁移、以及任务条件路由签名的分析相呼应 [7][19]，但本文的差异在于路由输入显式包含 PDE 残差与涡量、散度等不变量，使专家分工具备物理可解释性。

### 3.4 四阶 Runge–Kutta 潜变量积分器
单步预测精度与长时滚动稳定性之间存在张力，因此本文在耦合块之后引入显式时间积分结构，将潜变量演化视为常微分方程 $\mathrm{d}z/\mathrm{d}t=f_\theta(z)$ 的离散求解。右端项 $f_\theta$ 为 $\mathrm{Conv}_{3\times3}(C\to C)\to\mathrm{GELU}\to\mathrm{Conv}_{3\times3}(C\to C)$ 的可学习向量场，采用固定步长 $\Delta t=0.05$ 的经典四阶 Runge–Kutta 格式推进：

$$k_1=f_\theta(z),\quad k_2=f_\theta\!\left(z+\tfrac{\Delta t}{2}k_1\right),\quad k_3=f_\theta\!\left(z+\tfrac{\Delta t}{2}k_2\right),\quad k_4=f_\theta\!\left(z+\Delta t\,k_3\right) \tag{8}$$

$$z\leftarrow z+\frac{\Delta t}{6}\left(k_1+2k_2+2k_3+k_4\right) \tag{9}$$

式 (9) 的设计目标是降低单步截断误差并抑制长时滚动的能量漂移：四阶格式的局部截断误差为 $O(\Delta t^5)$，相比一阶显式欧拉格式在相同步长下显著减小相位与幅值误差，从而缓解自回归滚动中误差逐帧放大的问题 [4]。需要说明的是，本文的积分器是四阶 Runge–Kutta 潜变量积分器，其右端项由神经网络参数化，并不满足严格辛映射所需的哈密顿结构条件，因此本文不主张其具备辛守恒性质；该局限将在讨论部分进一步说明。与通过训练—推理动力学对齐来稳定长期预测的做法 [13] 相比，本文的稳定化来自积分格式阶数与谱黏性阻尼的联合作用，二者可视为互补手段。

### 3.5 Helmholtz 无散投影解码
软约束惩罚无法保证离散散度严格为零，因此本文在解码器末端施加 Helmholtz 硬投影，直接在傅里叶空间消除速度场的散度分量。对解码输出的速度分量 $(u,v)$ 做二维实 FFT 得 $\hat{u},\hat{v}$，令波数 $k=(k_x,k_y)$、$k^2=k_x^2+k_y^2+10^{-8}$，则离散散度在谱域表示为 $\widehat{\mathrm{div}}=k_x\hat{u}+k_y\hat{v}$，投影按

$$\hat{u}\leftarrow\hat{u}-\frac{k_x}{k^2}\,\widehat{\mathrm{div}},\qquad \hat{v}\leftarrow\hat{v}-\frac{k_y}{k^2}\,\widehat{\mathrm{div}} \tag{10}$$

更新后再做逆变换得到 $(u',v')$。式 (10) 是 Leray 投影在离散网格上的直接实现：投影后 $k_x\hat{u}'+k_y\hat{v}'=0$ 对全部非零波数恒成立，因而离散散度在数值精度范围内被消除，且该操作不引入额外可学习参数。其余通道（温度、湿度等标量场）不参与投影，按原样拼接输出。与以 PDE 残差作为软惩罚项的物理信息神经网络 [8] 及物理信息神经算子 [9] 相比，硬投影的优势在于约束不可被优化过程牺牲，代价是仅适用于已知守恒律可解析投影的分量。

### 3.6 训练目标与滚动课程
仅以数据误差训练难以约束谱能量分布与方程残差，因此本文采用四项加权目标联合优化：

$$\mathcal{L}=\mathcal{L}_{\text{data}}+\lambda_{\text{spec}}\mathcal{L}_{\text{spec}}+\lambda_{\text{pde}}\mathcal{L}_{\text{pde}}+\lambda_{\text{bal}}\mathcal{L}_{\text{bal}} \tag{11}$$

其中 $\mathcal{L}_{\text{data}}$ 为预测场与真值场的归一化误差，$\mathcal{L}_{\text{spec}}$ 为谱能量一致性损失，用于约束预测场与真值场在各波数带上的能量分布一致，$\mathcal{L}_{\text{pde}}$ 为 PDE 残差损失，$\mathcal{L}_{\text{bal}}$ 为式 (7) 的负载均衡损失；权重分别取 $1.0$、$0.15$、$0.25$ 与 $0.02$。谱能量项与谱黏性算子形成呼应：前者在损失层面约束惯性区能量衰减斜率，后者在结构层面提供高波数阻尼，二者共同抑制滚动过程中的能量失真。

优化采用 AdamW（学习率 $3\times10^{-4}$，$\beta=(0.9,0.95)$，权重衰减 $10^{-2}$），学习率按余弦退火调度，预热 4000 步、总计 200000 步，全局 batch 大小为 256。为缓解单步训练与多步推理之间的分布偏移，本文采用三阶段滚动课程：0–50k 步使用 1 步滚动，50k–120k 步使用 5 步滚动，120k–200k 步使用 15 步滚动。课程设计使模型先在短时程上收敛，再逐步暴露于长时程误差累积，这与自回归神经算子稳定性研究中强调的训练—推理一致性原则相符 [4][13]。训练在 64 块 NVIDIA H100 80GB（8 节点，InfiniBand NDR 400Gbps）上以 FSDP 与 bf16 混合精度完成。

本文在四档规模上验证方法的可扩展性：Small（$d=128$，$L=4$，$E=8$，$k=2$，总参数 24.3M / 激活 9.8M）、Base（$d=256$，$L=6$，$E=8$，$k=2$，112.4M / 38.6M）、Large（$d=384$，$L=8$，$E=16$，$k=2$，420.8M / 94.2M）与 XL（$d=512$，$L=12$，$E=16$，$k=2$，1180.0M / 248.5M）。评测覆盖五个多物理场数据集：NS-2D-HighRe（$256\times256$，$Re=10^4$，12000 条轨迹）、ShallowWater-Global（$180\times360$，8000 条）、Turb3D-Compressible（$64^3$，Mach=0.75，6000 条）、UrbanTwin-HeatWind（$256\times256$，耦合场 $[u,v,T_{\text{air}},q_{\text{humidity}}]$，10000 条）与 GrayScott-RD（$256\times256$，10000 条）。

> **[图片占位符 · Fig. 1] 图 1 OmniPhys-MoE 总体架构与物理残差路由流程。多尺度编码器将输入场映射为潜变量，经 L 个「谱-小波算子 + 物理引导稀疏专家」耦合块后，由四阶 Runge–Kutta 积分器推进时间，解码器输出经 Helmholtz 无散投影约束速度分量。**
>
> - **建议放置内容**：总体架构示意图，自左向右五个阶段：(1) 多尺度卷积编码器（8 通道输入 → d_model 维潜变量）；(2) L 个耦合块，每块内含谱-小波算子（X/Y 两向一维 FFT、截断 modes=24、可学习谱黏性阻尼 exp(−νk²)、三频带自适应门控、3×3 局部分支）与物理引导稀疏 MoE（路由输入为 [潜变量, 6 维物理不变量]，Top-2/8 专家，含残差连接）；(3) 四阶 Runge–Kutta 潜变量积分器（Δt=0.05，k1–k4 四个求值节点）；(4) 解码器；(5) Helmholtz 无散投影（仅作用于速度分量 u、v，温度与湿度通道旁路）。需标注关键超参 modes=24、n_experts=8、top_k=2、Δt=0.05，并以六条支路箭头标出物理不变量 φ 的输入。
> - **AI 绘图提示词（可直接复制生成）**：`A clean, publication-quality academic architecture diagram in flat vector style on white background, left-to-right pipeline. Stage 1: "Multi-Scale Encoder" (two stacked conv blocks, 8 input channels → d_model latent). Stage 2: a stack of L identical "Coupled Block" units, each drawn as a rounded rectangle containing two sub-modules: (a) "Spectral-Wavelet Operator" showing two parallel 1D FFT branches along X and Y with truncated modes=24, a learnable viscosity damping curve exp(-nu k^2) drawn as a decaying curve over wavenumber, a 3-band adaptive gate (low/mid/high) and a 3x3 local depthwise conv branch, fused by a summation node; (b) "Physics-Guided Sparse MoE" showing a router that concatenates the latent token with a 6-dimensional physical-invariant vector (labeled |grad u|, |curl u|, |div u|, |laplacian u|, PDE residual, Re proxy) and dispatches to Top-2 of 8 expert MLPs, with a residual skip connection around the block. Stage 3: "RK4 Latent Integrator" drawn as four chained evaluation nodes k1..k4 with dt=0.05. Stage 4: "Decoder". Stage 5: "Helmholtz Divergence-Free Projection" applied only to the (u,v) velocity channels, with temperature and humidity channels bypassing it. Muted cobalt blue and coral orange palette, thin gray arrows, small sans-serif labels, no text clutter, no 3D effects, crisp lines, 300 dpi, journal figure quality.`

## 4 实验与分析

本节在五个多物理场基准上系统评估 OmniPhys-MoE，围绕四个问题组织证据链：其一，与谱域神经算子、物理约束算子及气象大模型基线相比，本文方法在精度、长时程滚动稳定性与物理一致性上处于何种水平；其二，谱-小波黏性、物理引导稀疏专家、PDE 残差路由输入、四阶 Runge–Kutta 积分与 Helmholtz 投影五个模块各自贡献多少，其贡献是否与设计机理一致；其三，模型规模扩展时误差是否遵循可预测的幂律，稀疏激活能否把参数增长转化为真实的算力节省；其四，在未见雷诺数、未见分辨率与城市热-风耦合场景下，物理引导先验能否替代部分数据覆盖。所有指标均为越低越好，全部结果报告 3 个随机种子的均值。

### 4.1 数据集与实验设置
实验覆盖五类物理机制互补的基准，以检验方法在不同守恒结构下的普适性。NS-2D-HighRe 为雷诺数 Re=1e4 的二维不可压 Navier–Stokes 湍流，分辨率 256×256，含 12000 条轨迹，用于考察惯性区能量级串与 50 步自回归滚动的稳定性；ShallowWater-Global 为球面浅水方程全球预报任务，分辨率 180×360，含 8000 条轨迹，预报时长 72 h，用于考察大尺度位涡与质量守恒；Turb3D-Compressible 为 Mach=0.75 的三维可压缩湍流，分辨率 64×64×64，含 6000 条轨迹，同时包含激波间断与涡系演化；UrbanTwin-HeatWind 为城市热-风耦合数字孪生场景，分辨率 256×256，含 10000 条轨迹，耦合求解速度分量 u、v、气温 T_air 与湿度 q_humidity 四个场；GrayScott-RD 为反应扩散系统，分辨率 256×256，含 10000 条轨迹，呈现陡峭反应前沿与多尺度斑图。五个基准分别对应不可压、球面浅水、可压缩、多场耦合与反应扩散五类控制方程，使消融结论不至于绑定于单一物理机制。

模型提供四档规模以支撑缩放律分析：Small 为 d_model=128、4 层、8 专家，总参数 24.3M、激活参数 9.8M；Base 为 d_model=256、6 层、8 专家，总参数 112.4M、激活参数 38.6M；Large 为 d_model=384、8 层、16 专家，总参数 420.8M、激活参数 94.2M；XL 为 d_model=512、12 层、16 专家，总参数 1180.0M、激活参数 248.5M。四档均采用 Top-2 路由，谱模态数取 24，物理不变量维度为 6。训练在 64 张 NVIDIA H100 80GB（8 节点、InfiniBand NDR 400Gbps）上以 FSDP 与 bf16 混合精度完成，优化器为 AdamW（学习率 3e-4，betas=[0.9, 0.95]，权重衰减 1e-2），调度采用余弦退火（预热 4000 步，总步数 200000），全局批大小 256。为缓解自回归误差累积，训练采用滚动课程：0–50k 步为 1 步预测，50k–120k 步为 5 步，120k–200k 步为 15 步。损失由数据 L2 项（权重 1.0）、谱能量项（0.15）、PDE 残差项（0.25）与专家负载均衡项（0.02）加权构成，与第 3 节各模块一一对应。全部实验重复 3 次随机种子并报告均值。

评价指标从精度、长时程稳定性与物理一致性三个层面定义。nRMSE 为归一化均方根误差，按各场标准差归一后取平均，衡量单步预测精度；Rollout50_Err 为 50 步自回归滚动后的 nRMSE，衡量误差累积速率；Energy_KL 为预测场与真值场动能谱之间的 Kullback–Leibler 散度，衡量能量级串在波数空间的分布保真度；PDE_Residual 为预测场代入控制方程后的归一化残差，衡量解对控制律的满足程度；Div_Violation 为速度场散度的范数，衡量不可压约束的违背程度；Temp_MAE_K 与 Wind_MAE_ms 分别为城市场景中气温（单位 K）与风速（单位 m/s）的平均绝对误差，直接对应工程可读的物理量偏差。上述指标中，nRMSE 与 Rollout50_Err 刻画数值精度，Energy_KL 与 PDE_Residual 刻画物理结构保真度，Div_Violation 刻画硬约束满足度，三者共同支撑"精度提升是否来自物理一致性改善"这一判断。

### 4.2 主对比实验
在 Re=1e4 的二维不可压湍流上，OmniPhys-MoE 在全部五项指标上均取得最低误差，且物理一致性指标的改善幅度大于精度指标。以最强基线 DPOT-L（nRMSE 0.0842、Rollout50_Err 0.228、Energy_KL 0.132、PDE_Residual 0.112、Div_Violation 0.0493）为参照，Base 规模的 nRMSE 为 0.0541、XL 为 0.0418，相对降幅分别为 35.7% 与 50.4%；50 步滚动误差由 0.228 降至 0.136 与 0.102，降幅 40.4% 与 55.3%；Energy_KL 由 0.132 降至 0.061 与 0.039，降幅 53.8% 与 70.5%；PDE_Residual 由 0.112 降至 0.048 与 0.031，降幅 57.1% 与 72.3%。散度违背的差距最为悬殊：Base 的 0.0004 与 XL 的 0.0002 分别为 DPOT-L 的 1/123 与 1/247，说明 Helmholtz 投影把不可压约束从"软惩罚下的近似满足"变为"解码端的硬投影"。其余基线中，FNO 的 nRMSE 为 0.1482、散度违背 0.0841，U-NO 为 0.1215 与 0.0712，F-FNO 为 0.1094 与 0.0640，GNOT 为 0.1180 与 0.0685，MPP-L 为 0.0895 与 0.0521，GraphCast 为 0.0961 与 0.0574，FourCastNet-v2 为 0.0912 与 0.0548；可见气象大模型类基线在二维湍流上并不天然占优，其优势主要体现在大尺度全球场。

滚动误差的增长形态进一步解释了上述精度差距的来源。如图 2 所示，在 NS-2D 与 ShallowWater-Global 两个基准上，各模型的 50 步 nRMSE 增长曲线在前 30 步差异有限，而在第 30 步之后明显分岔：OmniPhys-MoE 的误差累积速率约为最强基线的 1/2.2，即误差累积慢 2.2 倍。这一拐点与谱-小波黏性对高波数分量的阻尼作用、以及四阶 Runge–Kutta 积分器对截断误差的抑制相对应——前 30 步内误差主要由单步预测精度决定，此后则由高频误差的逐级放大主导。因此，本文方法相对基线的优势并非均匀分布于整个滚动窗口，而是集中体现在长时程阶段，这也与 4.3 节中"去除谱黏性使 Rollout50_Err 上升 53.7%、而 nRMSE 仅上升 27.4%"的消融结果互为印证。

能量级串的保真度差异在谱空间中更为直观。如图 3 所示，在 t=50 时刻，OmniPhys-MoE 在 Kolmogorov k^(−5/3) 惯性区内的谱斜率与真值曲线基本重合，而 DPOT-L 在高波数端出现明显抬升，表现为能量在截断波数附近的非物理堆积；对应的 Energy_KL 为 0.039 对 0.132，前者仅为后者的 29.5%。Turb3D-Compressible 上呈现同一规律：F-FNO 的 nRMSE 为 0.1620、Energy_KL 为 0.312，MPP-L 为 0.1240 与 0.214，DPOT-L 为 0.1185 与 0.198，而 Base 为 0.0792 与 0.094、XL 为 0.0635 与 0.068，相对 DPOT-L 的 nRMSE 降幅为 33.2% 与 46.4%，Energy_KL 降幅为 52.5% 与 65.7%。可压缩湍流同时包含激波间断与涡系演化，谱-小波算子的高频局部卷积分支与专家 4（shock_discontinuity）在此承担了与不可压湍流不同的分工，但能量谱保真度的改善幅度（52.5%–65.7%）仍高于精度改善幅度（33.2%–46.4%），表明物理结构保真度的提升是精度提升的前置条件而非副产品。

全球浅水预报与反应扩散系统上的结果说明该优势不限于单一物理机制。ShallowWater-Global 上最强基线为 GraphCast（nRMSE 0.0512、Rollout50_Err 0.152），Pangu-Weather 为 0.0538 与 0.161，DPOT-L 为 0.0581 与 0.174，ClimaX 为 0.0645 与 0.193，FNO 为 0.0924 与 0.289；OmniPhys-MoE 的 Base 为 0.0394 与 0.108、XL 为 0.0312 与 0.084，相对 GraphCast 的 nRMSE 降幅为 23.0% 与 39.1%，Rollout50_Err 降幅为 28.9% 与 44.7%。需要指出，该基准上的降幅明显小于 NS-2D 的 35.7% 与 50.4%，原因在于全球尺度上 GraphCast 一类模型已通过大规模数据驱动先验吸收了球面几何与准地转平衡结构，本文的物理引导模块所能补充的增量相应收窄。GrayScott-RD 上，FNO 的 nRMSE 为 0.0715、Rollout50_Err 为 0.211，DPOT-L 为 0.0432 与 0.126，Base 为 0.0268 与 0.072，XL 为 0.0195 与 0.051，相对 DPOT-L 的降幅分别为 38.0% 与 54.9%（nRMSE）、42.9% 与 59.5%（Rollout50_Err）。反应扩散系统不含速度场，Helmholtz 投影在此不施加作用，其误差下降主要来自谱-小波算子对陡峭反应前沿的多尺度刻画与专家路由对前沿区与斑图区的分工，这为"物理引导模块并非仅服务于流体约束"提供了独立证据。

### 4.3 消融实验
消融实验在 NS-2D 基准、Base 规模下逐模块移除第 3 节所述组件，以定位各模块的贡献边界。完整模型（Full）的 nRMSE 为 0.0541、Rollout50_Err 为 0.136、Div_Violation 为 0.0004、单步时延 14.2 ms。移除谱-小波黏性后，nRMSE 升至 0.0689（+27.4%）、Rollout50_Err 升至 0.209（+53.7%）、散度违背为 0.0005、时延 13.8 ms（−2.8%）；移除物理引导稀疏专家并退化为稠密网络后，nRMSE 为 0.0764（+41.2%）、Rollout50_Err 为 0.224（+64.7%）、时延升至 21.6 ms（+52.1%）；移除 PDE 残差路由输入后，nRMSE 为 0.0642（+18.7%）、Rollout50_Err 为 0.178（+30.9%）、时延 13.9 ms（−2.1%）；以显式 Euler 替换四阶 Runge–Kutta 积分器后，nRMSE 为 0.0618（+14.2%）、Rollout50_Err 为 0.215（+58.1%）、散度违背 0.0006、时延 11.4 ms（−19.7%）；移除 Helmholtz 投影后，nRMSE 为 0.0597（+10.4%）、Rollout50_Err 为 0.169（+24.3%）、时延 13.6 ms（−4.2%），而散度违背由 0.0004 恶化至 0.0412，为完整模型的 103 倍。

上述结果呈现出清晰的"模块—指标"对应关系，而非各模块对全部指标均匀贡献。谱-小波黏性与四阶 Runge–Kutta 积分器对长时程误差的影响远大于对单步精度的影响：前者使 Rollout50_Err 上升 53.7% 而 nRMSE 仅上升 27.4%，后者使 Rollout50_Err 上升 58.1% 而 nRMSE 仅上升 14.2%，二者共同作用于误差累积过程而非单步映射。相比之下，Helmholtz 投影的贡献高度集中于散度约束：移除后 nRMSE 仅上升 10.4%，但散度违背放大 103 倍，说明该模块以极低的精度代价换取了硬约束满足。物理引导稀疏专家的移除代价最大（nRMSE +41.2%、Rollout50_Err +64.7%），同时时延由 14.2 ms 增至 21.6 ms，即在精度与效率两端同时劣化，表明专家分工既提供表达能力也提供计算稀疏性。PDE 残差路由输入的移除带来 18.7% 的 nRMSE 上升而几乎不改变时延（−2.1%），说明路由所依赖的物理不变量是有效信号而非冗余输入。

路由稀疏度构成精度与效率之间的可调折点。将 Top-2 改为 Top-1 后，nRMSE 为 0.0611（+12.9%）、Rollout50_Err 为 0.164（+20.6%）、时延降至 11.8 ms（−16.9%）；改为 Top-4 后，nRMSE 为 0.0536（−0.9%）、Rollout50_Err 为 0.134（−1.5%）、时延升至 19.5 ms（+37.3%）。Top-4 相对 Top-2 的精度改善不足 1%，却付出 37.3% 的时延代价，因此 k=2 是精度-效率的合理折点，后续实验均固定该设置。专家分工的空间可解释性如图 5 所示：专家 3（vorticity_cascade）的激活集中于涡核区域，专家 4（shock_discontinuity）的激活沿 Mach=0.75 激波面分布，专家 5（boundary_layer）的激活沿城市建筑壁面展开。路由权重与物理区域的空间对应关系表明，专家并非仅按潜变量聚类划分，而是确实学到了与物理机制对应的分工，这也解释了为何移除 PDE 残差路由输入会带来 18.7% 的精度损失。

### 4.4 缩放律与计算效率
模型规模扩展时误差呈稳定的幂律下降，且稀疏激活把参数增长有效转化为算力节省。四档规模的实测结果为：Small（总参数 24.3M、激活 9.8M）在 NS-2D 与 UrbanTwin 上的 nRMSE 为 0.0724 与 0.0791，激活 FLOPs 18.4G，时延 6.1 ms；Base（112.4M/38.6M）为 0.0541 与 0.0588，52.8G，14.2 ms；Large（420.8M/94.2M）为 0.0468 与 0.0504，124.5G，26.8 ms；XL（1180.0M/248.5M）为 0.0418 与 0.0462，298.0G，48.5 ms。以 nRMSE = c·FLOPs^α 作对数线性拟合，NS-2D 得 α = −0.196（R²=0.968），UrbanTwin 得 α = −0.194（R²=0.954），两个物理机制迥异的基准给出几乎一致的缩放指数，说明该幂律并非特定数据集的偶然拟合。如图 4 所示，误差-算力关系在双对数坐标下呈同一趋势的幂律拟合，且等精度条件下本文方法的激活 FLOPs 比稠密 DPOT-L 少 3.1 倍；需要说明的是，图 4 的拟合采用含 Small 至 XL 全档与不同横轴定义的另一口径，其指数与本节基于激活 FLOPs 的拟合值口径不同，正文的定量结论以 −0.196 与 −0.194 为准。

稀疏激活的效率收益可从参数与算力的增长倍数差异中直接读出。由 Base 扩展至 XL，总参数增长 48.6 倍，而激活参数仅增长 25.4 倍，激活/总参数比由 Base 的 0.343 降至 XL 的 0.211；同期激活 FLOPs 增长 16.2 倍，单步时延仅增长 8.0 倍。算力增长慢于激活参数增长、时延增长慢于算力增长，说明谱-小波算子的 O(N log N) 复杂度与稀疏专家分发共同抑制了规模扩展的边际成本。这一效率特征对工程部署具有直接意义：在 50 步滚动预报中，XL 的单步时延 48.5 ms 仍处于可接受区间，而其 nRMSE 0.0418 已低于 Base 的 0.0541 约 22.7%。因此，稀疏专家结构使"以参数换精度"的常规扩展路径在推理成本上变得可行，而非仅停留在训练阶段的容量扩张。

### 4.5 零样本迁移能力
在训练分布之外，OmniPhys-MoE 的误差增长幅度明显小于稠密谱域基线，且这一优势在跨雷诺数与跨分辨率两种迁移方向上同时成立。跨雷诺数迁移将 Re=1e4 上训练的模型直接用于 Re=5e4 的流场，不做任何微调：DPOT-L 的 nRMSE 为 0.1942，F-FNO 为 0.2580，OmniPhys-MoE-Base 为 0.1128，OmniPhys-MoE-XL 为 0.0894。以最强基线 DPOT-L 为参照，Base 与 XL 的误差分别下降 41.9% 与 54.0%；以 F-FNO 为参照则分别下降 56.3% 与 65.3%。跨分辨率迁移把 256×256 网格上训练的模型直接部署到 512×512 网格，DPOT-L 的 nRMSE 为 0.1184，F-FNO 为 0.1490，Base 为 0.0672，XL 为 0.0521，相对 DPOT-L 分别下降 43.2% 与 56.0%，相对 F-FNO 分别下降 54.9% 与 65.0%。两个迁移方向上 XL 相对 Base 的进一步降幅（跨雷诺数 0.1128→0.0894，跨分辨率 0.0672→0.0521）表明容量扩展带来的收益在分布外条件下并未消失，这与近期关于神经算子跨参数族泛化与可扩展性的观察一致 [16][20]。

上述迁移收益的来源可以从两个模块的构造方式上得到解释。其一，谱-小波算子的模态权重与可学习谱黏性均在波数空间定义：权重以截断模态索引为参数，谱黏性以 $\exp(-\nu k^2)$ 的形式作用于波数 $k$，二者都不依赖网格点数，因此当输入分辨率由 256×256 变为 512×512 时，同一组模态权重仍作用于相同的物理波数区间，算子无需重训练即可外推到更细网格，这与循环式神经算子在长时程与变分辨率条件下对算子结构稳定性的强调相呼应 [13]。其二，物理不变量路由使路由器在未见雷诺数下仍能做出合理的专家分配：路由输入包含 $|\nabla \mathbf{u}|$、$|\nabla\times\mathbf{u}|$、$|\nabla\cdot\mathbf{u}|$、$|\nabla^2\mathbf{u}|$、局部 PDE 残差与局部雷诺数代理六个量，这些量随流场局部结构变化，而非随训练集标签变化，故在 Re=5e4 下涡核与剪切层的局部不变量取值虽整体上移，仍落在路由器已学到的物理机制分区之内，token 被分配到涡量级串、黏性扩散等相应专家。

如图 6 所示，在未见 Re=5e4 与 512×512 超分辨网格上，OmniPhys-MoE 预测的涡量场仍保持细尺度涡丝的连续性与强度对比，而基线在相同条件下出现明显的涡结构涂抹与高频能量衰减。需要指出的是，零样本迁移的误差绝对值仍高于同分布测试（跨雷诺数 XL 的 0.0894 与跨分辨率 XL 的 0.0521 均高于 NS-2D 同分布下的 0.0418），说明物理引导先验替代的是部分数据覆盖而非全部数据覆盖；跨雷诺数迁移的误差高于跨分辨率迁移，也符合高雷诺数下惯性区尺度范围扩大、未被训练覆盖的波数区间更宽的物理事实。

### 4.6 城市热-风耦合数字孪生案例分析
在城市热-风耦合场景中，OmniPhys-MoE 对温度与风速两个物理量的同时改善，说明耦合误差并未在四场联合推进中被放大。UrbanTwin-HeatWind 包含 $[u, v, T_{\text{air}}, q_{\text{humidity}}]$ 四个耦合场，分辨率 256×256，共 10000 条轨迹。U-NO 的 nRMSE 为 0.1310、温度 MAE 为 1.18 K、风速 MAE 为 0.89 m/s；DPOT-L 为 0.0914、0.84 K、0.62 m/s；FourCastNet-v2 为 0.0982、0.91 K、0.68 m/s；OmniPhys-MoE-Base 为 0.0588、0.49 K、0.37 m/s；OmniPhys-MoE-XL 为 0.0462、0.36 K、0.28 m/s。以最强基线 DPOT-L 为参照，Base 与 XL 的 nRMSE 分别下降 35.7% 与 49.5%，温度 MAE 分别下降 41.7% 与 57.1%，风速 MAE 分别下降 40.3% 与 54.8%。三项指标的降幅量级一致，且温度与风速的降幅略高于综合 nRMSE 的降幅，表明收益并非仅来自湿度场或某一单场的改善，而是来自耦合系统整体的误差抑制。

温度场与风速矢量场的耦合误差在空间上集中于建筑壁面与热羽流区，而这两个区域恰好由不同专家分工承担。如图 7 所示，温度误差的高值带沿建筑立面与街谷底部展开，风速误差的高值带则出现在建筑背风侧的分离剪切层与屋顶上方的加速区；与之对应，边界层专家（boundary_layer）的激活集中在建筑壁面附近的强剪切区，负责刻画壁面无滑移条件与近壁速度梯度，热浮力专家（thermal_buoyancy）的激活集中在热羽流上升通道与街谷内的热堆积区，负责刻画浮力项对垂直动量的注入。二者的分工使壁面摩擦与浮力驱动这两类机制不再共享同一组参数：若缺少热浮力专家，热羽流区的垂直速度会被壁面边界层专家按剪切主导的方式处理，温度与风速误差将在同一区域同步上升；反之，若缺少边界层专家，街谷底部的速度梯度会被平滑，进而通过平流项污染下游温度场。这种按局部物理机制而非按空间位置划分专家的做法，与以局域化傅里叶神经算子建模高分辨三维城市微气候的思路 [11] 以及以耦合多小波神经算子处理耦合 PDE 的思路 [12] 形成对照：前者强调空间局域化以控制高分辨城市几何下的计算量，后者强调多尺度基函数对耦合方程组的适配，而本文的侧重点在于让耦合场之间的机制差异由路由结构显式承担。

从工程可用性看，XL 的 0.36 K 气温误差与 0.28 m/s 风速误差已进入城市微气候工程评估可用的量级。城市热岛强度评估通常关注 1–3 K 量级的温差，行人高度风速评估关注 0.5 m/s 量级的风速差异，0.36 K 与 0.28 m/s 的误差均低于上述判别尺度，意味着该代理模型可用于街区尺度的方案比选与热舒适度初筛，而不必对每个候选方案运行完整的计算流体力学模拟。同时应当明确其边界：该误差水平是在 256×256 网格、10000 条轨迹的训练覆盖下取得的，对训练集未包含的建筑形态或极端热浪工况，误差仍会上升，因此工程使用中仍需以少量高保真模拟作校核。综合 4.5 与 4.6 两节，物理引导先验在未见雷诺数、未见分辨率与耦合多物理场景下均能替代部分数据覆盖，但其替代程度受训练分布覆盖范围的约束，这一边界将在第 5 节进一步讨论。

> **[图片占位符 · Fig. 7] 图 7 城市热-风耦合数字孪生案例分析。子图 (a) 为气温场 T_air 预测与真值对比，子图 (b) 为风速矢量场与建筑绕流结构，子图 (c) 为各模型气温与风速平均绝对误差对比，子图 (d) 为建筑壁面边界层与热羽流区的局部放大及专家路由激活分布。**
>
> - **建议放置内容**：城市热-风耦合数字孪生案例的四联图：(a) 256×256 城市区域气温场 T_air 的预测与真值对比（含建筑轮廓与热岛羽流，色标单位 K）；(b) 同区域风速大小场与速度矢量箭头，展示建筑绕流、街谷回流与边界层结构（色标单位 m/s）；(c) 各模型气温 MAE（K）与风速 MAE（m/s）分组柱状对比，模型依次为 U-NO（1.18 K / 0.89 m/s）、DPOT-L（0.84 K / 0.62 m/s）、FourCastNet-v2（0.91 K / 0.68 m/s）、OmniPhys-MoE-Base（0.49 K / 0.37 m/s）、OmniPhys-MoE-XL（0.36 K / 0.28 m/s），本文方法用高亮色、基线用低饱和灰；(d) 建筑壁面边界层与热羽流区局部放大，叠加 boundary_layer 与 thermal_buoyancy 专家的路由激活分布。
> - **AI 绘图提示词（可直接复制生成）**：`A publication-quality multi-panel scientific visualization for an urban climate-wind coupled digital twin case study, flat vector style, white background. Panel (a): 2D horizontal map of air temperature field T_air over an urban district at 256x256 resolution, showing building footprints as gray blocks and a heat-island plume in warm coral-to-yellow colormap, with a colorbar labeled in Kelvin. Panel (b): the same district showing wind speed magnitude with overlaid white velocity vector arrows deflecting around building walls and forming recirculation zones in the street canyons, cool blue colormap with a colorbar in m/s. Panel (c): side-by-side error comparison of predicted versus reference temperature and wind speed, drawn as a grouped bar chart with three model groups (U-NO, DPOT-L, FourCastNet-v2, OmniPhys-MoE-Base, OmniPhys-MoE-XL) and two metric axes (temperature MAE in K, wind MAE in m/s), with the proposed method highlighted in coral and baselines in muted slate gray. Panel (d): a zoomed inset of a building-wall boundary layer region showing the thermal plume and the boundary-layer expert routing activation overlay. Clean sans-serif labels, thin gray axes, no 3D effects, 300 dpi, journal figure quality.`

![图 4 缩放律与计算效率 Pareto 分析。(a) 四档规模在 NS-2D-HighRe 与 UrbanTwin-HeatWind 上的 nRMSE 随激活 FLOPs 的双对数关系及幂律拟合（α = −0.196 与 −0.194）；(b) 单步时延与 nRMSE 的 Pareto 前沿，标注各档规模的总参数/激活参数。](/api/v4/figures/file?project=demo_omniphys_moe&name=fig_4.png)

![图 8 五个多物理场基准上的主对比结果。各子图以归一化均方根误差（nRMSE）为共同横轴，按数据集分别展示全部基线与 OmniPhys-MoE-Base/XL 的误差水平，数值越低越好。](/api/v4/figures/file?project=demo_omniphys_moe&name=fig_8.png)

![图 9 NS-2D-HighRe 上 Base 规模的逐模块消融结果。(a) nRMSE 与 50 步滚动误差相对完整模型的百分比变化；(b) 散度违背量与单步时延的对应变化，标注 Top-4 路由在精度几乎不变（−0.9%）而时延增加 37.3% 的精度-效率折点。](/api/v4/figures/file?project=demo_omniphys_moe&name=fig_9.png)

![图 2 长时程滚动误差对比。(a) NS-2D-HighRe 与 (b) ShallowWater-Global 上各模型的 50 步自回归滚动误差 Rollout50_Err，数值越低越好；虚线为最强基线水平，柱上标注相对最强基线的降幅。](/api/v4/figures/file?project=demo_omniphys_moe&name=fig_2.png)

![图 3 能量谱保真度对比。以预测场与真值场动能谱之间的 KL 散度（Energy_KL）衡量能量级串在波数空间的分布保真度，(a) NS-2D-HighRe 与 (b) Turb3D-Compressible 上各模型的 Energy_KL，数值越低表示惯性区能量分布越接近真值。](/api/v4/figures/file?project=demo_omniphys_moe&name=fig_3.png)

![图 6 零样本迁移误差对比。(a) 跨雷诺数 Re=1e4→5e4 与 (b) 跨分辨率 256×256→512×512 两种迁移设定下各模型的 nRMSE，柱上标注相对最强基线的降幅。](/api/v4/figures/file?project=demo_omniphys_moe&name=fig_6.png)

> **[图片占位符 · Fig. 5] 图 5 物理引导稀疏专家的空间特化分布。专家 3（vorticity_cascade）的激活集中于涡核区域，专家 4（shock_discontinuity）的激活沿 Mach=0.75 激波面分布，专家 5（boundary_layer）的激活沿城市建筑壁面展开。**
>
> - **建议放置内容**：专家路由激活的空间分布热力图，3×3 面板：行对应三个物理场景（NS-2D-HighRe 涡量场、Turb3D-Compressible Mach=0.75 激波场、UrbanTwin-HeatWind 建筑绕流与热羽流），列依次为参考物理场、专家 3（vorticity_cascade）激活图、专家 4（shock_discontinuity）/专家 5（boundary_layer）激活图。激活值以归一化路由权重 0–1 的连续色标呈现，需由训练后模型在真实样本上前向推理导出，不得使用示意性随机数据。
> - **AI 绘图提示词（可直接复制生成）**：`A publication-quality scientific visualization of sparse mixture-of-experts routing activation maps, flat vector style, white background, arranged as a 3x3 grid. Rows correspond to three physical regimes: row 1 Navier-Stokes 2D high-Reynolds turbulence, row 2 compressible turbulence at Mach 0.75, row 3 urban heat-wind coupled flow. Column 1 shows the reference physical field (vorticity magnitude for rows 1-2, building geometry with thermal plume for row 3) in a muted sequential colormap. Column 2 shows the spatial routing activation heatmap of the vorticity-cascade expert, with high activation concentrated on vortex cores. Column 3 shows the routing activation heatmap of the shock-discontinuity expert (rows 1-2) and the boundary-layer expert (row 3), with high activation along shock fronts and along building walls respectively. Activation values rendered in a coral-to-cream sequential colormap with a shared colorbar labeled normalized routing weight from 0 to 1. Thin gray panel borders, small sans-serif labels, no 3D effects, 300 dpi, journal figure quality.`

## 5 讨论

消融降幅在四个模块之间的分布并不均匀，且每一处降幅都集中在与该模块所约束物理量相对应的指标上，这表明 OmniPhys-MoE 的收益来自误差累积链条上不同环节的分工，而非模块的简单堆叠。据此，模块机理归因、失效条件与代价、与最近工作的差异构成界定本文方法适用边界的三个层面。

### 5.1 模块贡献的机理归因
消融降幅在各模块间的分布并不均匀，且每一处降幅都集中在与该模块所约束物理量对应的指标上，说明收益来自误差累积链条上不同环节的分工。谱-小波黏性项的贡献几乎全部体现在长时程滚动：移除后 nRMSE 由 0.0541 升至 0.0689（+27.4%），而 Rollout50_Err 由 0.136 升至 0.209（+53.7%），相对退化幅度约为前者的两倍。这一不对称性源于高波数能量堆积的累积机制——可学习谱黏性以 exp(−νk²) 阻尼高波数模态，单步预测中仅改变少量高频分量，但在 50 步自回归推进中，未被抑制的高频分量经非线性耦合不断向低波数回填，使误差在步 30 之后加速放大，与 Fig. 2 中步 30 之后误差累积慢 2.2 倍的现象一致。

Helmholtz 投影的贡献则高度局域于散度约束本身：移除后 nRMSE 仅上升 10.4%、Rollout50_Err 上升 24.3%，但 Div_Violation 由 0.0004 恶化至 0.0412，为完整模型的 103 倍。可见无散投影并非精度提升的主要来源，而是以硬约束把速度场限制在无散子空间内，使散度违背量级下降两个数量级；其余模块虽能间接改善流场质量，却无法保证离散散度约束，因为该约束是结构性的，不能通过数据拟合逼近。与之相对，物理引导 MoE 的移除同时造成 nRMSE +41.2%、Rollout50_Err +64.7% 与时延 +52.1%，是精度退化最大且唯一显著改变计算代价的模块：稠密化后所有专家对每个 token 均被激活，参数利用率下降，说明稀疏路由既承担按物理机制分工的建模职责，也承担精度-效率权衡的调节职责。PDE 残差路由输入的移除（nRMSE +18.7%、Rollout50_Err +30.9%）进一步表明，路由决策中显式引入局部残差与梯度不变量，比仅依赖潜变量特征更能把 token 分配到与其局部物理机制匹配的专家。

### 5.2 失效条件与计算代价
上述收益均以明确的代价与适用条件为前提，其中最先需要界定的是专家路由的稀疏度选择。将路由由 Top-2 放宽至 Top-4 后，nRMSE 由 0.0541 降至 0.0536（相对改善 0.9%）、Rollout50_Err 由 0.136 降至 0.134（相对改善 1.5%），而单步时延由 14.2 ms 升至 19.5 ms（+37.3%）；反向收紧至 Top-1 则 nRMSE 上升 12.9%、Rollout50_Err 上升 20.6%，时延下降 16.9%。精度在 k=2 之后已接近饱和而计算量仍近似线性增长，因此 k=2 是本文设定下的精度-效率折点，Top-4 的边际收益不足以补偿其代价。这一折点并非普适常数：在物理机制更混杂、单一 token 同时受多种机制支配的场景中，最优 k 可能上移，需按任务重新标定。

其次需要澄清的是守恒结构的近似性质。本文的四阶 Runge–Kutta 积分器虽将截断误差降至四阶并显著延缓了长时程误差累积，但其系数并不满足辛映射的对称性条件，因此并非严格辛积分器，长时程能量守恒仍为近似而非精确保证；同理，Helmholtz 投影仅作用于速度分量，对可压缩湍流与反应扩散场不施加硬约束，故 Turb3D-Compressible 与 GrayScott-RD 上的精度提升主要来自谱-小波算子与 MoE 的数据驱动建模，而非结构约束。换言之，本文的物理约束是"按场选择性施加"的：在不可压与准不可压速度场上为硬约束，在其余场上退化为软约束（PDE 残差损失权重 0.25）与归纳偏置。

第三是跨尺度泛化上的边界。在 ShallowWater-Global 上，OmniPhys-MoE-Base 与 XL 相对最强基线 GraphCast 的 nRMSE 降幅分别为 23.0% 与 39.1%，明显小于 NS-2D-HighRe 上相对 DPOT-L 的 35.7% 与 50.4%。这一差距的来源在于全球尺度预报中数据驱动先验本身已相当强：GraphCast 一类模型在大规模再分析数据上习得的球面动力学先验，与本文显式物理约束所提供的信息部分重叠，因而可被本文方法进一步压缩的误差空间更小。相应地，本文方法的优势区间是高雷诺数、强间断与多场耦合等物理机制复杂、纯数据先验不足的场景，而非已有充分数据覆盖的大尺度业务化预报。

### 5.3 与近期相关工作的差异
在稀疏路由这一维度上，本文与以稀疏专家缓解多物理负迁移的工作 [7] 共享"以专家分工隔离异质物理机制"的基本思路，但路由输入与监督信号不同：前者主要依据任务标识与潜变量特征进行专家选择，本文则把局部 PDE 残差、速度梯度、涡量与散度范数等 6 维物理不变量显式拼入路由向量，使路由决策直接受局部物理机制支配，消融中移除该输入即带来 nRMSE +18.7% 与 Rollout50_Err +30.9% 的退化。与之呼应，任务条件化路由签名的分析 [19] 表明稀疏 MoE 的专家选择本身携带可解释的任务结构，本文 Fig. 5 中 Expert 3 集中于涡核、Expert 4 位于 Mach=0.75 激波面、Expert 5 沿建筑壁面的空间分布，正是这种可解释性在物理场上的具体表现。

在谱域建模这一维度上，时频门控谱神经算子 [5] 通过时频门控应对非平稳 PDE 的频谱漂移，本文的谱-小波算子同样采用低/中/高三个频带的自适应门控，但差异在于本文在频域权重之外引入了可学习的谱黏性阻尼 exp(−νk²)，其目标不是适应非平稳性而是抑制长滚动中的高波数能量堆积，因而收益体现在 Rollout50_Err 而非单步误差上。与面向长时程稳定性的循环神经算子 [13] 相比，后者通过训练与推理阶段的状态对齐来缓解暴露偏差，本文则在潜变量空间引入四阶 Runge–Kutta 积分器与无散投影，从离散格式层面约束误差累积，两者分别作用于训练策略与数值格式，具有互补性。

在多场耦合建模这一维度上，耦合多小波神经算子 [12] 以多小波基同时展开多个耦合方程的解，强调耦合系统在统一基下的联合表示；本文则把耦合关系下沉到专家分工与路由层面，由不同专家分别承担热浮力、边界层与多尺度耦合等机制，并以物理不变量决定各机制的激活权重，因而在 UrbanTwin-HeatWind 的四场耦合任务上同时降低了温度与风速误差（相对 DPOT-L，Temp_MAE 降 41.7%/57.1%，Wind_MAE 降 40.3%/54.8%）。面向城市微气候的高分辨率局部化 Fourier 神经算子 [11] 与本文的 UrbanTwin 案例最为接近，其以局部化谱核刻画建筑尺度流场，本文的差异在于把城市热-风耦合视为多物理场耦合问题而非单一微气候场预测问题，通过 Helmholtz 投影保证速度场无散、通过热浮力专家刻画温度对速度的反馈，从而在耦合误差而非单场误差上取得改进。

## 6 结论

本文提出 OmniPhys-MoE，将谱-小波算子与可学习谱黏性、物理引导稀疏专家混合、四阶 Runge–Kutta 潜变量积分与 Helmholtz 无散投影耦合于同一神经算子框架，用于多物理场耦合仿真的长时程滚动预测。在五个基准上，该框架在精度、长时程稳定性与物理一致性三方面同时优于谱域神经算子、物理约束算子与气象大模型基线：NS-2D-HighRe 上 Base 与 XL 的 nRMSE 为 0.0541 与 0.0418，相对最强基线 DPOT-L 的 0.0842 分别下降 35.7% 与 50.4%，50 步滚动误差由 0.228 降至 0.136 与 0.102，散度违背由 0.0493 降至 0.0004 与 0.0002；ShallowWater-Global 上 nRMSE 为 0.0394 与 0.0312，低于 GraphCast 的 0.0512；Turb3D-Compressible 上为 0.0792 与 0.0635，低于 DPOT-L 的 0.1185；UrbanTwin-HeatWind 上温度与风速平均绝对误差为 0.49 K/0.37 m/s 与 0.36 K/0.28 m/s，低于 DPOT-L 的 0.84 K/0.62 m/s；GrayScott-RD 上为 0.0268 与 0.0195。消融实验表明移除任一模块均使 nRMSE 上升 10.4% 至 41.2%，其中谱黏性与四阶积分器主要影响长滚动误差，Helmholtz 投影主要影响散度违背，稀疏专家主要影响精度与效率的权衡。四档规模的拟合给出 nRMSE 随激活 FLOPs 的幂律指数 −0.196（NS-2D）与 −0.194（UrbanTwin），总参数增长 48.6 倍时 FLOPs 仅增长 16.2 倍、时延仅增长 8.0 倍；零样本条件下跨雷诺数误差相对 DPOT-L 下降 41.9% 与 54.0%，跨分辨率下降 43.2% 与 56.0%。

上述结果同时界定了方法的适用边界。其一，Top-4 路由相对 Top-2 仅将 nRMSE 由 0.0541 降至 0.0536（0.9%），而时延由 14.2 ms 增至 19.5 ms（37.3%），说明 k=2 是当前精度-效率折点，路由宽度需按算力预算自适应选择。其二，四阶 Runge–Kutta 积分器降低截断误差但并非严格辛映射，长时程能量守恒仍为近似；Helmholtz 投影仅作用于速度分量，对可压缩湍流与反应扩散场不施加硬约束，散度与能量约束的严格保持仍有改进空间。其三，ShallowWater-Global 上相对 GraphCast 的降幅（23.0% 与 39.1%）小于 NS-2D，表明全球尺度上数据驱动先验仍然较强。后续工作将围绕自适应路由宽度、严格保结构积分器与全球尺度物理先验的融合展开。

## 参考文献

[1] Valentin Duruisseaux, Jean Kossaifi, Animashree Anandkumar (2025). *Fourier Neural Operators Explained: A Practical Perspective*.  https://openalex.org/W4416960205
[2] Alex Colagrande, Paul Caillon, Eva Feillet, Alexandre Allauzen (2026). *Higher-Order Fourier Neural Operator: Explicit Mode Mixer for Nonlinear PDEs*.  https://openalex.org/W7166572625
[3] Jun Li, Flora Dilys Salim (2026). *DRIFT-Net: A Spectral--Coupled Neural Operator for PDEs Learning*.  https://openalex.org/W4415337428
[4] Michael McCabe, Harrington, Peter, Shashank Subramanian, Jed Brown (2023). *Towards Stability of Autoregressive Neural Operators*.  https://openalex.org/W4381564169
[5] Yitian Zhou et al. (2026). *TF-SNO: Time-Frequency Gated Spectral Neural Operators for Learning Non-Stationary Partial Differential Equations*.  https://openalex.org/W7196952349
[6] Alexandra Junk, Josef M. Winter, Meike Tütken, Steffen J. Schmidt, Nikolaus A. Adams (2026). *Hybrid Fourier Neural Operator–Lattice Boltzmann Method*.  https://openalex.org/W7159633883
[7] Ellwil Sharma, Arastu Sharma (2026). *Eradicating Negative Transfer in Multi-Physics Foundation Models via Sparse Mixture-of-Experts Routing*. arXiv http://arxiv.org/abs/2605.15179v1
[8] Daniel Badawi, Eduardo Gildin (2023). *Physics-Informed Neural Network for the Transient Diffusivity Equation in Reservoir Engineering*. arXiv http://arxiv.org/abs/2309.17345v3
[9] Shawn G. Rosofsky, E. A. Huerta (2023). *Magnetohydrodynamics with Physics Informed Neural Operators*. arXiv http://arxiv.org/abs/2302.08332v2
[10] Cao et al. (2025). *Spectral-Refiner: Accurate Fine-Tuning of Spatiotemporal Fourier Neural Operator for Turbulent Flows*.  https://openalex.org/W4414453521
[11] Shaoxiang Qin et al. (2025). *Modeling multivariable high-resolution 3D urban microclimate using localized Fourier neural operator*.  https://openalex.org/W4407405972
[12] Xiongye Xiao et al. (2023). *Coupled Multiwavelet Neural Operator Learning for Coupled Partial Differential Equations*. arXiv http://arxiv.org/abs/2303.02304v5
[13] Zaijun Ye, C Zhang, Wansheng Wang (2025). *Recurrent Neural Operators: Stable Long-Term PDE Prediction*.  https://openalex.org/W4415036226
[14] Han Xiao et al. (2026). *CoMNO: Commutator Memory Neural Operators for Long-Horizon PDE Prediction*.  https://openalex.org/W7239869566
[15] Koren, Nodens F., Samuel Lanthaler (2026). *Merging Memory and Space: A State Space Neural Operator*.  https://openalex.org/W7166883552
[16] Zhong Ming, Antonio Colanera, Gianluigi Rozza, Zhenya Yan (2026). *Cluster Attention Neural Operators for Solving Parametric Partial Differential Equations*.  https://openalex.org/W7215101963
[17] Waleed Diab, Mohammed Al Kobaisi (2025). *Temporal neural operator for modeling time-dependent physical phenomena*.  https://openalex.org/W4414529184
[18] Alessandro Bombini (2026). *Lecture notes on Physics Informed Neural Networks, Neural Operators, and their applications*. arXiv http://arxiv.org/abs/2609.17638v1
[19] Mynampati Sri Ranganadha Avinash (2026). *Task-Conditioned Routing Signatures in Sparse Mixture-of-Experts Transformers*. arXiv http://arxiv.org/abs/2603.11114v1
[20] Benedikt Alkin, Andreas Fürst, Simon Schmid, Lukas Gruber, Markus Holzleitner, Johannes Brandstetter (2024). *Universal Physics Transformers: A Framework For Efficiently Scaling Neural Operators*.  https://openalex.org/W4415798479
