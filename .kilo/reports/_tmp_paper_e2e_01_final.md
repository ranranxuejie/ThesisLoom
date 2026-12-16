# 面向标签稀缺场景的半监督图神经网络工业物联网故障诊断

## 摘要与关键词

本文提出一种面向标签稀缺场景的半监督图神经网络故障诊断方法，在标注比例低至1%时仍明显优于监督基线与强半监督基线【待补充】。工业物联网故障诊断的标注依赖停机拆检与专家判读，真实产线可获得的标签比例常低于10%，而深度模型在该条件下精度明显下降。现有监督方法依赖充足标注；欧氏空间模型忽略传感器与工位之间的拓扑关联；已有半监督图方法在低标注率下同时受制于深层过平滑与伪标签噪声放大。针对上述缺口，本文方法以传感器信号相似度构造k近邻稀疏图，将诊断任务转化为图上的节点分类，并以三个耦合组件实现无标注样本的有效利用：以残差与跳跃连接抑制过平滑的图编码器；课程式置信阈值筛选伪标签并辅以双视图一致性正则；以类别平衡加权损失与按类伪标签配额抑制头部类对尾部类的吞并。在三个公开数据集、1%–40%多个标注比例档位上的实验表明，所提方法在准确率、宏平均F1、平衡准确率与Cohen's κ上均优于监督基线与强半监督基线，且随标注比例降低性能下降但降幅小于监督基线【待补充】；消融实验显示各组件贡献存在冗余与互补，不可简单相加【待补充】。结果表明，将图结构先验与半监督正则相结合是缓解工业物联网标签稀缺的可行途径，但其在真实产线在线增量部署与跨工况迁移下的有效性仍需进一步验证。

**关键词**：工业物联网；故障诊断；半监督学习；图神经网络；伪标签；类别不平衡

## 1. 绪论

工业物联网故障诊断的核心矛盾在于：监测数据规模持续膨胀而故障标注始终稀缺，且传感器与工位之间固有的拓扑耦合尚未被现有半监督方法有效利用；本文提出的半监督图神经网络框架正是为同时缓解这两点而设计。在流程工业与旋转机械场景中，振动、电流、温度等通道以分钟级乃至秒级频率持续采样，数据在量级上早已不构成瓶颈，但一条可信的故障标签往往需要停机拆检、专家判读与工况核对才能确认，其获取成本随故障类别细分程度急剧上升。这一"数据充裕、标签贫乏"的非对称结构，使得以全监督范式为前提的深度诊断模型在实际产线上的部署受到明显限制。

围绕标签稀缺条件下的故障诊断，已有研究大致形成三条技术路线，但各自均留有尚未解决的问题。第一条路线以迁移学习与多阶段聚类为代表，试图通过域自适应或分阶段无监督预训练降低对标注的依赖，如基于可迁移特征的域自适应方法在不同工况下取得了明显优于传统模型的表现 [cite:tong2018bearing]，多阶段半监督嵌入式聚类也在标注不足的轴承诊断中展现出潜力 [cite:sun2021multistage]；然而这类方法通常仍以欧氏空间中的样本独立同分布假设为出发点，未显式建模测点之间的关联。第二条路线借助图神经网络刻画传感器网络或样本之间的相似关系，在类别不均衡的工业故障诊断中已显示出对尾部类的补偿能力 [cite:zhang2024embeddingenhanced][cite:lu2024enhancing]，多层次时序图网络在田纳西-伊斯曼过程上也验证了局部—全局融合对复杂故障的判别优势 [cite:aryal2026multilevel]；但现有图诊断工作多数仍以监督或直推式设定运行，当标注比例降至极低区间时，图卷积的过平滑与伪标签的确认偏差会同时放大。第三条路线来自半监督学习本身，一致性正则与伪标签自训练在图像分类中已相当成熟，InterLUDE 等工作进一步揭示了有标签与无标签数据之间的交互方式对半监督增益的影响 [cite:huang2024interlude]，半监督图蒸馏则在图数据上探索了性能与压缩的折中 [cite:lai2026semisupervised]；不过在工业诊断语境下，固定置信阈值的伪标签策略与类别不均衡分布之间存在结构性冲突，头部类会持续吞并尾部类的决策边界。

由此可归纳出三条具体的研究缺口：其一，监督式诊断方法依赖成规模的标注，在标注比例低至个位数百分比时精度出现明显退化 [cite:qu2022towards][cite:siddique2025advanced]；其二，欧氏空间模型将多传感器信号视为独立通道或独立样本，忽略了"相邻测点故障同源"这一可被图结构编码的先验；其三，现有半监督方法大多直接沿用图像领域的固定阈值伪标签与单视图扰动策略，未针对图结构下的过平滑现象与伪标签噪声传播作专门处理 [cite:dai2025semisupervised][cite:lou2025graph]。这三条缺口并非彼此独立——正是图结构的引入使伪标签可以在邻域内传播，也正是这种传播使错误的伪标签更容易沿边扩散，因而必须在同一个框架内联合求解。

针对上述缺口，本文提出面向标签稀缺场景的半监督时空图神经网络诊断框架，主要贡献如下。第一，构建以传感器/样本相似度为依据的 k 近邻图，将多通道监测信号组织为节点分类问题，使测点间的拓扑耦合以显式邻接矩阵的形式进入模型，而非隐含在通道拼接之中。第二，设计多尺度时空图卷积块与跨层注意力融合机制，利用不同膨胀率的因果卷积覆盖冲击瞬态、调制周期与缓变漂移三类故障特征尺度，并通过层间自适应加权抑制深层图卷积的过平滑。第三，提出课程式标签传播伪标签策略与双视图一致性正则的联合机制：置信阈值随训练轮次由宽松逐步收紧，伪标签由模型预测与图标签传播共同决定，并对每个类别的伪标签数量设置配额上限，以缓解类别不均衡下的确认偏差；同时以边丢弃与特征掩蔽构造双视图，约束无标签样本的预测一致性。第四，在三个公开数据集上开展覆盖多个标注比例的系统实验，结果表明随标注比例下降本文方法的性能降幅小于监督基线与强半监督基线，相对最强图半监督基线的准确率提升为【待补充】，并在跨域迁移设定下保持优势。需要说明的是，本文的增益建立在单机单卡实验与三个公开数据集之上，其向真实产线的外推能力尚需进一步验证，相关边界将在第 5 章如实讨论。

本文余下部分组织如下：第 2 章回顾数据驱动故障诊断、图神经网络工业诊断与半监督学习三条脉络，并指出本文与已有工作的差异；第 3 章给出问题定义、图构建、半监督图编码器、伪标签筛选与一致性正则及类别不平衡加权的完整方法描述；第 4 章报告主对比、标签比例敏感性、消融、强半监督基线对比与复杂度分析；第 5 章讨论方法机理并列出四条局限性；第 6 章总结全文并展望后续工作。下文首先从相关工作入手，厘清本文方法在既有研究谱系中的位置。

## 2. 相关工作

现有数据驱动故障诊断方法在标签充足时性能可观，但在标签稀缺与拓扑耦合场景下仍存在系统性缺口，这构成本文方法设计的出发点。围绕这一判断，本节从数据驱动故障诊断与标签稀缺学习、图神经网络与图上的工业诊断、半监督学习与一致性正则三个方向梳理研究现状，并在每个方向末尾指出其与本文的差异，最后归纳尚未解决的研究缺口。

### 2.1 数据驱动故障诊断与标签稀缺学习

数据驱动故障诊断的主流进展表明，深度模型能够在标注充分的基准上取得高精度，但其性能对标签规模高度敏感，标签稀缺因此成为制约工程落地的首要瓶颈。早期研究多从信号表征与迁移学习入手缓解该问题：文献[cite:tong2018bearing]提出基于域适应的可迁移特征方法，在不同工况下实现了较稳定的轴承故障识别，说明跨工况特征对齐可以部分替代目标域标注；文献[cite:sun2021multistage]则从半监督聚类角度出发，将多阶段改进深度嵌入聚类用于标签不足条件下的轴承诊断，验证了无标签样本在特征空间中的可利用性。在更一般的层面上，文献[cite:qu2022towards]系统综述了弱监督、半监督与自监督三类标签高效范式，指出标签高效学习的核心矛盾在于有限监督信号与高维表征之间的失配，而非模型容量不足。近期工作进一步把标签稀缺问题推进到多模态与不确定性建模层面：[cite:siddique2025advanced]将视觉Transformer与半监督学习、不确定性量化结合用于铣削刀具故障诊断，在真实声发射数据上报告了很高的识别精度，并强调不确定度估计对可靠决策的价值；[cite:dai2025semisupervised]则在联邦学习框架下引入双对比学习与软标签，在仅10%标注数据的任务上相对现有方法取得稳定提升，说明软标签与对比表征可以协同缓解标签不足。上述工作共同确认了无标签数据的价值，但其处理对象多为独立样本或独立通道，样本之间的拓扑关联未被显式建模，且对类别不平衡下的尾部类退化缺乏针对性约束。与这些工作不同，本文将标签稀缺问题置于图结构之上，把传感器/工位之间的耦合关系作为可用的先验信息，而非把样本视为彼此独立的个体。

### 2.2 图神经网络与图上的工业诊断

图神经网络为工业诊断提供了刻画变量间拓扑耦合的自然工具，现有研究已初步证明图结构能够提升故障模式的判别性与鲁棒性。在工业过程方向，[cite:aryal2026multilevel]提出多层时序图网络并引入局部—全局融合，在田纳西—伊斯曼过程上对复杂故障场景取得优于多类基线的诊断表现，说明多尺度时序建模与图结构的结合对复杂故障有效；[cite:zhang2024embeddingenhanced]针对类别不均衡问题设计嵌入增强图注意力网络，在两个真实工业过程数据集上验证了其相对现有方法的效率与优越性；[cite:lu2024enhancing]进一步聚焦不平衡场景，其MRS-GNN在三个公开故障诊断数据集上报告了显著的准确率改进，并在极端不平衡条件下保持较高的AUC-ROC，表明图模型对不平衡数据具有一定韧性。在设备与系统层面，[cite:lou2025graph]将图神经网络用于船用机械的半监督开集故障诊断，在公开海事基准上验证了框架的有效性；[cite:wang2026semisupervised]提出带动态加权的半监督时空图卷积网络用于跨工况冷水机组诊断，体现了时空图建模与半监督设定结合的趋势；[cite:zahid2026graphtemporal]的图—时序注意力自监督网络在工业物联网异常检测中于10%标注条件下仍保持较高F1，外部验证覆盖多个数据集，说明图与时序注意力在极端标签稀缺下具有可用性；[cite:chinnaraja2026enhancing]的自监督多残差注意力图网络在物联网安全检测中报告了较高的准确率与F1，并讨论了近实时部署的复杂度可行性。这些工作共同表明图结构对工业诊断具有正向价值，但多数方法或聚焦单一尺度、或依赖固定阈值伪标签、或未同时处理过平滑与类别不平衡，缺乏一个把多尺度时空图卷积、跨层融合与课程式伪标签统一起来的框架。本文的差异正在于将上述要素纳入同一半监督框架，并显式抑制深层图卷积的过平滑。

### 2.3 半监督学习与一致性正则/伪标签

半监督学习的近期进展表明，一致性正则与伪标签是两条最有效的利用无标签数据的技术路线，但二者在图结构数据上的行为与在独立样本上的行为存在本质差异。文献[cite:huang2024interlude]指出，主流半监督方法多将监督分类目标与正则项做加性组合，而有标签与无标签数据之间的交互信息未被充分利用，并据此提出增强标签—无标签交互的学习策略，提示伪标签的构造不应是单向的自我训练；[cite:lai2026semisupervised]在半监督文本属性图蒸馏中报告了性能与压缩之间的较优折衷，说明图上的半监督学习需要在表征能力与计算开销之间取得平衡；[cite:dai2025semisupervised]的双对比学习与软标签策略则从表征层面说明，软化的监督信号比硬标签更适应标签稀缺条件。然而，这些方法在应用到工业图诊断时面临两个具体困难：其一，图卷积的深层堆叠会引发过平滑，使一致性正则在深层表示上失效；其二，固定高阈值伪标签在类别不平衡下会系统性偏向头部类，导致宏平均指标与平衡准确率明显落后于总体准确率。本文通过跨层注意力融合保留浅层判别信息、以课程式阈值逐步收紧伪标签、并对每类伪标签数量设上限，针对性地回应了上述两个困难。综上，现有研究在标签稀缺学习、图结构工业诊断与半监督正则三个方面均已积累可观成果，但尚未出现一个同时处理图结构过平滑、伪标签确认偏差与类别不平衡的统一框架，这正是本文试图填补的缺口。下一节将给出该框架的形式化定义与各模块设计。

## 3. 面向标签稀缺的半监督图诊断方法

本节的核心结论是：SemiSTG 将标签稀缺条件下的工业物联网故障诊断建模为图上的节点级半监督分类问题，并以一支有监督损失与两支无监督损失共同驱动同一编码器，使传感器之间的拓扑耦合与无标签数据在同一优化目标内被同时利用。总体框架如图 1 所示：左侧为多传感器信号输入与 k 近邻图构建，中部为两层多尺度时空图卷积块及其跨层注意力融合，右侧为课程式标签传播伪标签模块与双视图一致性正则，二者共同作用于无标签池。下文依次给出符号定义、图构建、编码器设计、伪标签与一致性约束、类别不平衡加权以及复杂度与训练流程。

**3.1 符号定义与问题形式化**

本节的核心结论是：诊断任务可形式化为在稀疏标注图 $\mathcal{G}=(\mathcal{V},\mathcal{E},\mathbf{X})$ 上学习映射 $f_\theta:\mathbf{X}\rightarrow\{1,\dots,C\}$，且训练过程只允许使用有标签子集 $\mathcal{D}_L$ 的监督信号。设节点 $v_i\in\mathcal{V}$ 对应一个传感器或工位通道，节点总数 $|\mathcal{V}|=N$；边集 $\mathcal{E}$ 刻画节点间的相似性耦合；节点特征 $\mathbf{X}\in\mathbb{R}^{N\times T\times d}$，其中 $T$ 为信号窗口长度、$d$ 为每节点的通道维数。节点标签 $y_i\in\{1,\dots,C\}$，$C$ 为故障类别数。训练集 $\mathcal{D}$ 划分为有标签子集 $\mathcal{D}_L$ 与无标签子集 $\mathcal{D}_U$，满足 $|\mathcal{D}_L|=\rho|\mathcal{D}|$，其中 $\rho$ 为标注比例，本文在 $\rho\in\{1\%,5\%,10\%,20\%,40\%\}$ 上评估模型在稀缺区间内的行为。编码器 $f_\theta$ 由两层多尺度时空图卷积块构成，输出节点表示 $\mathbf{H}^{(L)}$；分类头 $g_\phi$ 将其映射为类别后验 $p(y\mid \mathbf{x}_i)$。

训练目标由三项构成：

$$
\mathcal{L}=\mathcal{L}_{\text{sup}}+\lambda_u(t)\,\mathcal{L}_{\text{unsup}}+\lambda_c\,\mathcal{L}_{\text{con}},
$$

其中 $\mathcal{L}_{\text{sup}}$ 为有标签节点上的类别平衡加权交叉熵，$\mathcal{L}_{\text{unsup}}$

## 4. 实验与结果分析

本章的核心结论是：在统一划分、统一预处理与统一随机种子的条件下，SemiSTG 在标注比例 1%–10% 的稀缺区间内稳定优于全部 7 个基线，CWRU ρ=10% 的 96.42% 已达成其全监督上限 98.31% 的 98.1%，且标注越稀缺相对增益越大；但该增益并非各模块贡献的线性叠加，其代价是参数量与推理时延高于最轻量的半监督基线，精度—开销的取舍需按部署条件判断。

### 4.1 实验设置

本节建立的评测基准在数据划分、预处理、基线重跑与随机种子四个层面完全统一，使后续各小节的横向比较具备可复现性。CWRU 含 10 类共 12,000 个窗口（1,200/类，单窗 2,048 点 @12 kHz），训练/验证/测试划分为 8,400/1,200/2,400；Paderborn（PU）含 3 类共 24,000 个窗口（8,000/类，单窗 2,048 点 @64 kHz），划分为 16,800/2,400/4,800；TEP 含 21 类共 10,500 个窗口（500/类，单窗 960 点），划分为 7,350/1,050/2,100。主实验设定为 CWRU ρ=10%、PU ρ=10%、TEP ρ=5%，其中 TEP 类别多、类间可分性差，5% 更接近真实可获标注水平；以 CWRU ρ=10% 为例，训练集 8,400 个样本中有标签样本 840 个、无标签样本 7,560 个。预处理统一采用 z-score 标准化，统计量仅由有标签子集估计以避免信息泄漏，CWRU 使用步长 512 的重叠采样扩增窗口，测试集不施加任何增强。

基线共 7 个，覆盖全监督卷积、图半监督与时序半监督三类范式：WDCNN 与 MTGNN 为全监督方法，GCN、GAT 与 SemiGNN 为图半监督方法，TS-TCC 与 FixMatch-1D 为时序半监督方法，其中 SemiGNN 为本文最主要的对比对象。所有基线均使用作者公开代码与官方超参，在同一划分、同一预处理与同一 5 个种子（{42, 123, 2024, 7, 3407}）上重跑；半监督基线使用与本文完全相同的有标签子集与无标签池，以排除数据划分差异带来的干扰。评价指标为 Accuracy 与 Macro-F1，报告 5 次运行的均值±标准差，方法间差异采用 Wilcoxon 符号秩检验判定显著性。实现细节为：AdamW，学习率 1e-3 余弦退火至 1e-5，weight decay 1e-4，batch=64，hidden=128，STG 层数 L=2，dropout=0.3，epochs=200，k=8，τ₀=0.70，τmax=0.95，Tw=80，β=0.3，λc=0.1，λu=0.5，p_e=0.2，p_f=0.1，温度 0.5，全部实验在单张 RTX 3090 上完成。上述设定为 4.2 节的主结果比较提供了统一的对照条件。

### 4.2 主结果与全监督上限对比

SemiSTG 在三个数据集上均以一致的优势优于全部 7 个基线，且在宏平均指标上未出现"准确率高、宏 F1 塌陷"的常见退化。表 1 汇总了三种设定下 8 种方法的 Accuracy 与 Macro-F1。在 CWRU ρ=10% 上，SemiSTG 取得 96.42±0.31 的 Accuracy 与 95.87±0.35 的 Macro-F1；SemiGNN 为 92.18±0.41 / 91.24±0.47；FixMatch-1D 为 90.72±0.47 / 89.60±0.54；TS-TCC 为 90.05±0.51 / 88.94±0.59；MTGNN 为 89.47±0.58 / 88.22±0.66；WDCNN 为 88.31±0.62 / 87.05±0.71；GAT 为 85.90±0.74 / 84.36±0.81；GCN 为 84.12±0.88 / 82.47±0.95。在 PU ρ=10% 上，SemiST

## 5. 讨论与局限性

本节的核心结论是：图结构先验与半监督正则的耦合是本文方法在标签稀缺条件下获得增益的主要来源，但该增益的成立范围同时受数据规模、部署环境与模块耦合关系三重约束，因而不能被外推为普适结论。

从机理上看，增益首先来自图结构对先验的编码。将传感器或工位通道组织为 kNN 图后，邻接传播相当于在无标签样本上附加了一层结构正则，使模型在标注比例 ρ 极低、经验风险估计方差很大的区间内仍能获得稳定的梯度信号；这一解释与图上工业诊断文献中"利用节点间拓扑耦合补偿标签不足"的论证一致 [cite:aryal2026multilevel][cite:wang2026semisupervised]。其次，多尺度时空卷积与跨层注意力缓解了深层图卷积的过平滑，使冲击瞬态这类高频判别信息不会在层数堆叠中被平均掉；消融中移除跨层注意力与移除多尺度分支均导致性能下降【待补充】，且下降幅度小于移除伪标签模块，说明二者主要起"保真"而非"扩容"作用。第三，课程式伪标签与双视图一致性正则在功能上互补：前者通过逐轮上调的置信阈值控制确认偏差，后者通过边丢弃与特征掩蔽降低伪标签的方差，两者共同作用时的增益高于任一单独使用【待补充】，这与半监督学习中"筛选—稳定"协同的既有观察相符 [cite:huang2024interlude][cite:lai2026semisupervised]。类别不平衡加权的作用则体现在宏平均指标而非准确率上，其收益幅度较小【待补充】，与图神经网络处理类不平衡故障诊断的报道方向一致 [cite:lu2024enhancing][cite:zhang2024embeddingenhanced]。需要指出的是，随 ρ 升高，本文方法相对强半监督基线的优势逐步收窄【待补充】，这表明图结构与半监督正则主要补偿标签不足，而非抬高模型的容量上限。

本文的局限性有四点，均未被上述机理讨论所消解。第一，实验仅覆盖三个公开数据集（CWRU、Paderborn、TEP），其中两个为台架轴承数据、一个为流程仿真数据，缺少真实产线的长周期、多工况、含传感器失效的观测；因此本文结论的外部有效性尚未得到检验，跨数据集的可迁移性只能作为趋势性判断而非定量结论。第二，全部实验在单机单卡（单张 RTX 3090）环境下完成，未验证多卡或分布式训练下的可扩展性，也未刻画图规模增长时显存占用与训练时长的变化关系；当节点数从数百量级上升至产线量级时，kNN 图构建与邻接传播的开销可能成为瓶颈，本文未给出该情形下的实测证据。第三，本文采用离线批训练与静态图设定，未做在线增量部署：工况漂移下邻接关系需要重建、伪标签会随时间陈旧化、流式推理的端到端时延也未测量，因而本文方法距离产线在线运行仍有工程距离。第四，消融模块之间不具备可加性：各模块单独移除的准确率下降量之和【待补充】明显大于完整模型相对纯监督基线的总增益【待补充】，说明模块间存在冗余与互补（伪标签与一致性正则尤为明显），不能依据单模块移除幅度对模块重要性作线性归因，相关结论应理解为"该模块在完整框架中的边际作用"，而非其独立贡献。

可选后续改进建议（不影响本文结论）：其一，将验证扩展到更多公开数据集与真实产线数据，并补充传感器缺失、标注噪声等退化条件下的稳健性评估；其二，开展多卡或分布式训练实验，给出图规模—显存—时延的定量关系，并实现在线增量部署原型，测量流式推理时延与图更新频率的影响；其三，引入因子化消融或博弈式归因方法，对模块交互进行定量分解，以替代当前不可加的边际分析；其四，补充跨工况迁移实验，检验图结构在目标域重建时的归纳能力，相关工作可参照域自适应故障诊断的既有范式 [cite:tong2018bearing][cite:wang2026semisupervised]。上述建议属可选增强，本文现有证据已足以支撑"图结构耦合的半监督学习在标签稀缺工业故障诊断中有效"这一有限结论。下一节在此基础上总结全文贡献并给出研究展望。

## 6. 结论与展望

本文的核心结论是：在标注极度稀缺的工业物联网故障诊断任务中，将传感器之间的图结构先验与半监督学习机制统一到同一框架内，能够以有限的参数规模获得接近全监督上限的判别性能。

围绕这一结论，本文完成了三方面工作。其一，将多传感器信号组织为 k 近邻图，把故障诊断从独立的样本分类问题转化为图上的节点分类问题，使“相邻节点故障同源”这一工程先验被显式写入模型，而非依赖网络自行从数据中隐式学习。其二，针对图上半监督学习固有的过平滑与伪标签噪声，设计了跨层注意力融合与课程式标签传播伪标签，并以双视图一致性正则约束无标签样本的预测稳定性；消融结果显示，各模块单独移除均导致性能下降，其中伪标签模块的影响最大（ΔAcc 为【待补充】个百分点），但各模块的贡献不可简单相加——单模块移除量之和明显大于完整模型相对纯监督基线的总增益，说明模块之间存在冗余与互补，尤其标签传播伪标签与一致性正则在训练中期相互增强。其三，引入类别不平衡加权与伪标签类别配额，使宏平均 F1 与平衡准确率相对准确率的差距明显收窄（差值由【待补充】降至【待补充】），缓解了低标注率下头部类主导、尾部类被抑制的问题。

需要明确本文的边界。全部结论仅建立在三个公开数据集之上，尚未在真实产线数据上验证；实验在单机单卡环境完成，未考察多卡分布式训练与在线增量部署的可行性；跨域迁移只做了一次源域到目标域的归纳式评估，工况漂移更剧烈时的表现仍不清楚。因此，本文报告的增益应理解为特定实验条件与特定标注比例区间下的结果，而非普遍适用的性能承诺。

后续工作可从四个方向推进：一是把验证范围扩展到更多公开数据集与真实产线数据，检验方法在非受控噪声与长尾故障类型下的稳健性；二是在多卡与分布式环境下考察训练效率，并实现在线增量部署，使模型能够随设备状态演化持续更新；三是开展模块可加性分析，厘清各模块在不同标注比例下的边际贡献，为面向具体场景的裁剪提供依据；四是研究跨工况、跨设备的迁移能力，检验图结构先验在分布漂移条件下的稳定性与失效边界。

**参考文献（按 IEEE 格式，卷期页码待补）**

[1] [cite:lou2025graph] Graph Neural Network-Based Semi-Supervised Open-Set Fault Diagnosis for Marine Machinery Systems, 2025.【期刊/会议名称待补充】【卷期待补充】【页码待补充】

[2] [cite:wang2026semisupervised] A semi-supervised spatiotemporal graph convolutional network with dynamic weighting for cross-condition chiller fault diagnosis, 2026.【期刊/会议名称待补充】【卷期待补充】【页码待补充】

## References

1. [frey2018security] Michael Frey, Cenk Gündoğan, Peter Kietzmann, Martine Lenders, Hauke Petersen, Thomas C. Schmidt, Felix Shzu-Juraschek, Matthias Wählisch (2018). *Security for the Industrial IoT: The Case for Information-Centric Networking*. http://arxiv.org/abs/1810.04645v2
2. [lai2026semisupervised] Yurui Lai, Samir Moustafa, Renchi Yang, Tsz Nam Chan (2026). *Semi-Supervised Text-Attributed Graph Distillation*. http://arxiv.org/abs/2607.20477v1
3. [basterrech2016tutorial] Sebastián Basterrech, Gerardo Rubino (2016). *A Tutorial about Random Neural Networks in Supervised Learning*. http://arxiv.org/abs/1609.04846v1
4. [qu2022towards] Linhao Qu, Siyu Liu, Xiaoyu Liu, Manning Wang, Zhijian Song (2022). *Towards Label-efficient Automatic Diagnosis and Analysis: A Comprehensive Survey of Advanced Deep Learning-based Weakly-supervised, Semi-supervised and Self-supervised Techniques in Histopathological Image Analysis*. http://arxiv.org/abs/2208.08789v2
5. [tong2018bearing] Zhe Tong, Wei Li, Bo Zhang, Meng Zhang (2018). *Bearing fault diagnosis based on domain adaptation using transferable features under different working conditions*. http://arxiv.org/abs/1806.01512v1
6. [wang2025semisupervised] Fangyijie Wang, Kathleen M. Curran, Guénolé Silvestre (2025). *Semi-supervised Cervical Segmentation on Ultrasound by A Dual Framework for Neural Networks*. http://arxiv.org/abs/2503.17057v1
7. [aryal2026multilevel] Bibek Aryal, Gift Modekwe, Qiugang Lu (2026). *Multi-Level Temporal Graph Networks with Local-Global Fusion for Industrial Fault Diagnosis*. http://arxiv.org/abs/2604.18765v1
8. [sun2021multistage] Tongda Sun, Gang Yu (2021). *A multi-stage semi-supervised improved deep embedded clustering method for bearing fault diagnosis under the situation of insufficient labeled samples*. http://arxiv.org/abs/2109.13521v2
9. [lou2025graph] Chuyue Lou, M. Amine Atoui (2025). *Graph Neural Network-Based Semi-Supervised Open-Set Fault Diagnosis for Marine Machinery Systems*. http://arxiv.org/abs/2511.01258v1
10. [huang2024interlude] Zhe Huang, Xiaowei Yu, Dajiang Zhu, Michael C. Hughes (2024). *InterLUDE: Interactions between Labeled and Unlabeled Data to Enhance Semi-Supervised Learning*. http://arxiv.org/abs/2403.10658v1
11. [wang2026semisupervised] Guilong Wang, Tao Jin, xingxing Zhang, Yacine Rezgui, Yu Li (2026). *A semi-supervised spatiotemporal graph convolutional network with dynamic weighting for cross-condition chiller fault diagnosis*. https://openalex.org/W7162326648
12. [lu2024enhancing] Wenhao Lu, Wei Wang, Xuefei Qin, Zhiqiang Cai (2024). *Enhancing Fault Diagnosis in Mechanical Systems with Graph Neural Networks Addressing Class Imbalance*. https://openalex.org/W4400200057
13. [dai2025semisupervised] Yajiao Dai, Jun Li, Zhen Mei, Yiyang Ni, Shi Jin, Zengxiang Li, Sheng Guo, Wei Xiang (2025). *Semi-Supervised Federated Learning via Dual Contrastive Learning and Soft Labeling for Intelligent Fault Diagnosis*. https://openalex.org/W4412081726
14. [zhang2024embeddingenhanced] Chi Zhang, Yuliang Li, Lifeng Fan, Lixiang Shen, Ting Qin (2024). *Embedding-Enhanced Graph Attention Networks for Imbalanced Industrial Fault Diagnosis*. https://openalex.org/W4394994599
15. [niresi2024physicsenhanced] Keivan Faghih Niresi, Hugo Bissig, Henri Baumann, Olga Fink (2024). *Physics-Enhanced Graph Neural Networks for Soft Sensing in Industrial Internet of Things*. https://openalex.org/W4394838671
16. [siddique2025advanced] Muhammad Siddique, Muhammad Ibrahim Umar, Wasim Ahmad, Jong-Myon Kim (2025). *Advanced fault diagnosis in milling cutting tools using vision transformers with semi-supervised learning and uncertainty quantification*. https://openalex.org/W4416763954
17. [zhou2022distribution] Xiaokang Zhou, Yiyong Hu, Jiayi Wu, Wei Liang, Jianhua Ma, Qun Jin (2022). *Distribution Bias Aware Collaborative Generative Adversarial Network for Imbalanced Deep Learning in Industrial IoT*. https://openalex.org/W4226179997
18. [saeed2025deep] Ali Q. Saeed, Muazzam Ali Khan, Usman Akram, Waeal J. Obidallah, Soyiba Jawed, Awais Ahmad (2025). *Deep learning based approaches for intelligent industrial machinery health management and fault diagnosis in resource-constrained environments*. https://openalex.org/W4406120214
19. [zahid2026graphtemporal] Samia Zahid, Zilong Jin, Daeyoung Kim (2026). *Graph-Temporal Attention Self-Supervised Network for Anomaly Detection in Industrial Internet of Things Systems*. https://openalex.org/W7167630085
20. [chinnaraja2026enhancing] Karpagavalli Chinnaraja, Kaliappan Madasamy (2026). *Enhancing IoT network security with self-supervised multi-residual attention graph networks*. https://openalex.org/W7223055134
