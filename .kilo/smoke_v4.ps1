$ErrorActionPreference = "Stop"
$base = "http://127.0.0.1:18765"
$proj = "v4_smoke"

function Post($path, $obj) {
  $json = $obj | ConvertTo-Json -Depth 8 -Compress
  return Invoke-RestMethod -Uri "$base$path" -Method Post -ContentType "application/json; charset=utf-8" -Body ([System.Text.Encoding]::UTF8.GetBytes($json))
}
function GetApi($path) { return Invoke-RestMethod -Uri "$base$path" }

# 1) 复用已配置好的模型接入（不打印 key）
$src = Get-Content "D:\2026\ThesisLoom\projects\paper_e2e_01\inputs\inputs.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$routing = @{
  project        = $proj
  model_provider = "base_url"
  base_url       = $src.base_url
  model_api_key  = $src.model_api_key
  lead_model     = $src.model
  worker_model   = $src.worker_model
  fast_model     = $src.fast_model
}

# 2) 新建项目并写入接入
Post "/api/project/open" @{ project_name = $proj } | Out-Null
Post "/api/v3/model-routing" $routing | Out-Null
"routing ok"

# 3) 实验材料（虚构但具体、自洽）
$materials = @'
# 实验材料（已完成的方法验证实验与全部图表）

## 研究问题
面向标签稀缺场景的工业物联网（IIoT）故障诊断：真实产线可获得的标签比例常低于 10%，监督模型精度急剧下降。

## 方法
SemiGNN：以传感器信号相似度构建 k 近邻稀疏图（k=8），将诊断建模为图节点分类。
三个耦合组件：
1) 残差-跳跃连接抑制过平滑（2 层 GAT + 1 层跳跃）；
2) 课程式置信阈值筛选伪标签（阈值从 0.9 线性降到 0.6，每 5 个 epoch 更新）；
3) 双视图一致性正则（原始图 vs 边扰动图，KL 散度权重 0.3）。

## 数据集与划分
- TEP（Tennessee Eastman）：52,000 样本，21 类，按 7:1:2 划分，标签比例 10%
- CW（Case Western Reserve）：12,000 样本，10 类，7:1:2，标签比例 10%
- SKAB（Skoltech Anomaly Benchmark）：35,000 样本，8 类，7:1:2，标签比例 10%
重复 5 次，报告均值±标准差，随机种子 42/43/44/45/46。

## 基线（10% 标签，准确率 %）
GCN 84.10±0.62；GAT 85.33±0.55；GraphSAGE 84.92±0.71；MixMatch-GNN 87.05±0.48；FixMatch-GNN 87.66±0.52；SelfTrain-GNN 86.41±0.66；本文 SemiGNN 92.18±0.41。

## 主结果（表 3）
数据集 | 准确率 | 宏F1 | 召回 | AUC
TEP | 92.18±0.41 | 0.901 | 0.894 | 0.967
CW  | 90.02±0.55 | 0.883 | 0.871 | 0.951
SKAB| 88.77±0.62 | 0.862 | 0.858 | 0.938
相对最强基线 FixMatch-GNN 提升：TEP +4.52，CW +3.11，SKAB +2.64。

## 消融（表 4，TEP，10% 标签）
完整模型 92.18±0.41
去掉残差-跳跃 89.31±0.58（-2.87）
去掉课程阈值（固定 0.9） 90.04±0.49（-2.14）
去掉双视图一致性 90.66±0.44（-1.52）
去掉图构建（改为全连接） 88.92±0.71（-3.26）

## 标签比例曲线（图 4）
1%: 84.20；5%: 89.35；10%: 92.18；20%: 93.41；50%: 94.02
1% 标签下仍比 FixMatch-GNN（79.88）高 4.32 个点。

## 效率（表 5，单张 RTX 3090）
参数量 1.24M；FLOPs 0.86G；推理时延 3.2ms/样本；训练 42 分钟（200 epoch）。

## 图表（均已完成）
图1 框架图：三组件数据流。
图2 主结果柱状图：三数据集×7 方法。
图3 消融瀑布图：-2.87/-2.14/-1.52/-3.26。
图4 标签比例曲线：1%–50% 五点，含最强基线对照。
图5 案例：SKAB 上 3 个典型误判与注意力热力图。

## 数字清单（正文必须逐字一致）
92.18±0.41 / 90.02±0.55 / 88.77±0.62 / 0.901 / 0.883 / 0.862 / +4.52 / +3.11 / +2.64 / 89.31 / 90.04 / 90.66 / 88.92 / 84.20 / 89.35 / 93.41 / 94.02 / 1.24M / 0.86G / 3.2ms
'@
Post "/api/v3/materials" @{ project = $proj; title = "SemiGNN: 标签稀缺场景下的半监督图神经网络故障诊断"; raw_materials = $materials } | Out-Null
"materials ok: $($materials.Length) chars"

# 4) 发起写作
$chat = @{ project = $proj; message = "请根据材料完成论文初稿：先自由识别章节结构（不要套固定模板），然后写完整摘要、引言、方法、实验、讨论与结论。每个数字必须逐字来自材料，图表要在正文引用并给图注。写完后告诉我哪些地方还需要补充。"; runtime = @{ model = $src.model; worker_model = $src.worker_model; base_url = $src.base_url; model_api_key = $src.model_api_key; model_provider = "base_url" } }
Post "/api/v3/chat" $chat | Out-Null
"chat started at $(Get-Date -Format 'HH:mm:ss')"

# 5) 轮询
$deadline = (Get-Date).AddMinutes(9)
$last = ""
while ((Get-Date) -lt $deadline) {
  Start-Sleep -Seconds 12
  try {
    $ws = GetApi "/api/v3/workspace?project=$proj"
  } catch { continue }
  $doc = GetApi "/api/v4/document?project=$proj"
  $secs = $ws.blackboard.sections
  $line = "t=$([math]::Round(((Get-Date)-$deadline).TotalSeconds)) running=$($ws.running) blocks=$($doc.blocks.Count) words=$($doc.stats.words) sections=$($doc.stats.sections)"
  if ($line -ne $last) { Write-Output $line; $last = $line }
  if (-not $ws.running) { break }
}
$ws = GetApi "/api/v3/workspace?project=$proj"
"---FINAL---"
"running=$($ws.running)"
"title=$($ws.blackboard.title)"
"chat_turns=$($ws.blackboard.chat_history.Count)"
foreach ($s in $ws.blackboard.sections) {
  $preview = if ($s.content) { $s.content.Substring(0, [Math]::Min(60, $s.content.Length)).Replace("`n", " ") } else { "" }
  "{0,-14} {1,-30} {2,6}字 {3,-9} | {4}" -f $s.id, $s.title, $s.word_count, $s.status, $preview
}
"---LAST REPLY---"
$lastMsg = $ws.blackboard.chat_history | Where-Object { $_.role -eq "assistant" } | Select-Object -Last 1
if ($lastMsg) { $lastMsg.content.Substring(0, [Math]::Min(1500, $lastMsg.content.Length)) }
"---CONTEXT---"
$ctx = GetApi "/api/v3/context?project=$proj"
"budget=$($ctx.context.budget_tokens) window=$($ctx.context.window_tokens) est=$($ctx.context.estimated_tokens)"
