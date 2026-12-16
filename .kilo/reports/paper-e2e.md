# ThesisLoom 论文写作端到端验证报告（paper-e2e）

- 验证员：paper-e2e（子智能体）
- 时间：2026-12-17 00:34–01:05（Asia/Shanghai）
- 被测服务：后端 http://127.0.0.1:18765（进程 PID 52912，启动时间 2026-12-16 23:28:49，二进制来自 `go-build.../thesisloom.exe`，**验证期间未重启**）
- 项目：`projects/paper_e2e_01`（保留，供 lead 检查）
- 材料：`.kilo/reports/paper-e2e-fixture.md`（虚构实验，全部数字自洽，见第 9 节核对）
- 模型：`base_url=https://agi.tongji.edu.cn/v1`，lead/worker/fast 均为 `DeepSeek-V4.1-Flash`，API key 复用项目配置，**报告中一律以 `***` 代替**
- 未修改任何源码；未重启/终止任何服务；未删除已生成项目数据

> ⚠️ 说明：验证期间仓库里有**其他协作者正在新增源码**（`internal/attach/`、`internal/writer/`、`internal/standards/`、`internal/appcfg/`、`internal/swarm/document.go`，mtime 00:39–00:49，均为 git untracked）。运行中的二进制构建于 23:28:49，**这些新代码不在被测进程里**。本报告所有结论针对"正在运行的服务行为"，并对新增但未接入的代码单独标注。

---

## 0. 结论

**部分能：系统能在 16 分钟内产出一份"看起来像论文"的 10,713 字初稿，但不能顺利完成一份可用于投稿的初稿。**

具体判定：

| 维度 | 结果 | 说明 |
|---|---|---|
| 从材料到章节骨架 | ✅ 能 | `/api/v3/materials` 后自动建 7 章骨架（但章标题是英文，见 P1-6） |
| 单轮完成全文初稿 | ❌ 不能 | 4 轮对话、440k tokens，仍未写出完整的第 4 章 |
| 正文语言/文风 | ✅ 较好 | 学术语体、结论前置、过渡句基本到位 |
| 数字一致性 | ⚠️ 部分 | 第 4 章已写出的数字**逐字正确**；但摘要/讨论仍有 13 处 `【待补充】` 未回填 |
| 图表引用 | ❌ 不能 | 全文只引用了 `图 1`、`表 1`；`图 2–图 5`、`表 2–表 6` **一次都没出现** |
| 结构完整性 | ❌ 不能 | 第 4 章只有 4.1、4.2，缺 4.3–4.7（跨域/消融/标签比例/效率/案例），且 4.2 结尾**截断在半句** |
| 无人工介入的可用性 | ❌ 不能 | 用户必须把数字**再手打一遍到对话框**才能让系统动笔（第 3 轮系统明确拒绝写作并要求补数据） |

**最核心的原因**：系统把"实验材料"当成一段 3600 字符的提示词片段塞给 Lead（`truncateRaw(bb.RawMaterials, 3600)`），Lead 永远看不到表格与数字清单；而真正写正文的 writer 虽然拿到全量材料，却受 3500 output token 上限截断；再加上 Lead 单轮 180s / 80k token 的硬预算，一次写作轮次在"读完材料"之前就烧完了。

---

## 1. 验证路径（真实用户路径，全部走 HTTP API）

| 步骤 | 接口 | 结果 |
|---|---|---|
| 1 | `POST /api/project/open {"project_name":"paper_e2e_01"}` | ok，项目目录创建；**同时把全局 active project 改成 paper_e2e_01** |
| 2 | `POST /api/v3/model-routing`（base_url / lead / worker / fast / key） | ok，key 写入 `projects/paper_e2e_01/inputs/inputs.json` |
| 3 | `GET /api/v3/models?project=paper_e2e_01` | ok，返回 15 个模型，含 `DeepSeek-V4.1-Flash` |
| 4 | `POST /api/v3/materials`（title + raw_materials 16,288 字符） | ok，自动建 7 章骨架并触发 audit |
| 5 | `POST /api/v3/chat` ×4 轮 + `GET /api/v3/workspace` 轮询 | 见第 2 节时间线 |
| 6 | `GET /api/v3/export/download?project=...&format=md` | 15,578 字符 md |
| 7 | `GET /api/v3/context`、`/api/v3/memory`、`/api/v3/memory/rule` | 见第 5 节 |

---

## 2. 时间线与每轮实际行为

| 轮次 | 起止 | 用时 | 终止原因 | 章节变化 |
|---|---|---|---|---|
| T1 | 00:41:14 → 00:48:1x | ~7 min | **`max_wall_time budget reached (315.9s/180.0s)`** | 7 章全部 drafted，但第 4 章只有 13 字 |
| T2 | 00:48:53 → 00:51:5x | ~3 min | **`max_tokens budget reached (84890/80000)`** | **0 章变化**（全部预算用于 read/search） |
| T3 | 00:52:16 → 00:53:1x | ~1 min | 正常结束 | **0 章变化**，Lead 拒绝动笔并要求用户补数据 |
| T4 | 00:54:32 → 00:57:3x | ~3 min | **`max_tokens budget reached (83922/80000)`** | 第 4 章 13 字 → 1,668 字（**截断**） |

T1 内部阶段（来自 `/api/v3/workspace` 的 plan 与 SSE 事件）：
`理解需求并规划` → `query_knowledge_base`×2 → `search_memory` → `search_past_decisions` → `run_deep_research`（68,668 ms，新增 20 篇 PaperCard）→ `query_knowledge_base`×3 → `update_outline` → `save_writing_preference` → `draft_sections`（132,710 ms，7 章并行）→ `汇总并回复用户`。

**T1 的真实失败点**：draft 完成后 Lead 已无预算，无法检查/补写第 4 章，于是把"7 章已起草"当成成功回复用户。

---

## 3. 产出评估

### 3.1 字数与结构

| 章节 | word_count | 状态 | 问题 |
|---|---|---|---|
| 摘要与关键词 | 575 | drafted | 含 2 处 `【待补充】`（T1 材料损坏时写入，后续未回填） |
| 1. 绪论 | 2,038 | drafted | 正常 |
| 2. 相关工作 | 2,419 | drafted | 有 2.1/2.2/2.3 三个子节（**只有这一章有子节，结构不一致**） |
| 3. 方法 | 1,139 | drafted | **writer 输出 3,500 tokens 打满上限**，内容被截断 |
| 4. 实验与结果分析 | 1,668 | drafted | 只有 4.1、4.2；缺 4.3–4.7；4.2 **截断在 `…SemiGNN（92.18±`** |
| 5. 讨论与局限性 | 1,649 | drafted | 含 5 处 `【待补充】`（消融/增益数字缺失） |
| 6. 结论 | 1,225 | drafted | 正常 |
| **合计** | **10,713** | — | 目标 9,000–11,000，**字数达标但结构严重残缺** |

导出 md 的标题层级：`#` 题目 + 6 个 `##` + 3 个 `###`（仅第 2 章）+ `## References`。第 4 章的子节 `4.1/4.2` 是 T4 新写的 writer 自己加的 `###`。

### 3.2 数字一致性（对 fixture 第 11 节数字清单逐项核对）

- ✅ **已写入的第 4 章数字 100% 与材料一致**：`96.42±0.31 / 95.87±0.35`、`92.18±0.41 / 91.24±0.47`、`90.72±0.47 / 89.60±0.54`、`90.05±0.51 / 88.94±0.59`、`89.47±0.58 / 88.22±0.66`、`88.31±0.62 / 87.05±0.71`、`85.90±0.74 / 84.36±0.81`、`84.12±0.88 / 82.47±0.95`、`98.31`、`τ₀=0.70 / τmax=0.95` 全部逐字正确（T4 我把数字直接贴进对话框后）。
- ❌ **缺失**：表 2（跨域）、表 3（消融）、表 4（伪标签演化）、表 5（标签比例）、表 6（效率）、图 2–5 的所有数字**一个都没进正文**。
- ⚠️ 13 处 `【待补充】` 停留在摘要与讨论里——系统**不会**在后续轮次自动回填占位符。

### 3.3 图表引用

- 图：`图 1` 出现 1 次（方法章），`图 2/3/4/5` **0 次**。
- 表：`表 1` 出现 1 次，`表 2–6` **0 次**。
- 用户材料第 10 节明确要求"每张图表在正文中至少被引用一次，且引用句需给出核心结论"——**完全未满足**。系统没有任何"图表引用覆盖率"校验。
- 另一层原因：`bb.figures = 0`——系统里没有"图表资产"实体（`FigureAsset` 只能由 `generate_figure` 工具生成 SVG/Mermaid）。用户"已完成的图 1–5"在系统看来只是材料里的一段文字，**无法被编号、引用、校验**，也无法进入导出。

### 3.4 语言与跨节衔接

- 语言：中文学术语体达标（"这一'数据充裕、标签贫乏'的非对称结构"等表达质量较高），引用格式 `[cite:doc_id]` 正常（36 处）。
- 跨节衔接：T1 的 7 章是**并行独立生成**的，彼此只看得到"章标题 + 状态 + 字数"（`formatOutlineForPrompt`），因此出现"第 2 章有三层子节、其它章没有"、"讨论章讨论的消融结论在第 4 章并不存在（因为第 4 章没写）"这类结构性脱节。
- 重复：同一条技术路线（"多阶段聚类/迁移学习"）在第 1 章与第 2.1 节各讲一遍（"多阶段"出现 2 次 / 1 次，"迁移学习"1 次 / 1 次），属轻中度重复，因为两者互不可见。

### 3.5 导出文件

`projects/paper_e2e_01` 目录保留。导出 md 副本：`.kilo/reports/_tmp_paper_e2e_01_final.md`（15,578 字符）。

---

## 4. 问题清单（按严重度）

### P0（阻断"完成初稿"这一目标）

#### P0-1 Lead 的系统提示只保留材料前 3600 字符 → 永远看不到实验数据
- **证据**：`internal/swarm/prompt.go:101-105`
  ```go
  Text: "## Immutable user materials (facts; never alter, never extrapolate)\n" +
        truncateRaw(bb.RawMaterials, 3600) +
        "\nRule: any number you write must appear verbatim in the block above; otherwise mark it 【待补充】 ..."
  ```
  实测：`prompt_log` 的系统提示共 11,664–32,732 字符，`fidelity` 段在 `## 2.7 总损失` 附近被切断（正是第 3,600 字符处）；Lead 在 T3 的回复原文：
  > "我上下文中「用户材料」区块仍然是编码损坏的 `map[...]` 串，且内容在 `λ_u(t)=0.5·exp(...)` 处**被截断**……**第11节「数字清单」、表1–表6 的单元格数值、图1–图5 的说明文字，一个字都没有传进来。**"
- **用户影响**：Lead 是"数字保真"的唯一守卫，但它看不到数字；于是要么让 writer 瞎写，要么（T3 实际发生）拒绝动笔、要求用户重贴数据 → 端到端写作卡死。
- **改进**：材料不做固定字符截断，改为"结构化材料块 + 按需检索"：把 `数字清单/表格` 抽成可检索的 chunk（项目已有 RAG，`indexed_chunks=112`），并在 fidelity 段给出"材料目录 + 行号索引"，让 Lead 用 `read_materials(section)` 精确取；或至少把截断上限提到 32k 字符并附 `truncated:true` 标记。

#### P0-2 系统提示增量只"追加"不"替换"，旧内容永久驻留 → 材料已更正但模型仍以旧内容为准
- **证据**：`internal/swarm/context.go:357-370`
  ```go
  rebuild := bb.PromptCommit == nil || len(bb.PromptCommit.Sections) == 0 || len(bb.PromptLog) > maxPromptLogMessages
  if assembly.Rebuilt { promptLog = []ChatMessage{{system, assembly.Full}} } else if delta != "" { promptLog = append(promptLog, ChatMessage{system, assembly.Delta}) }
  ```
  实测：T1 时材料是损坏内容；我在 T2 前修正了 `raw_materials`（16,288 字符、含"数字清单"），`fidelity` 段 digest 变化 → 只**追加**一条 `### 更新：fidelity` 的 delta，**旧的损坏全文仍留在 messages 里**。T3 的 Lead 因此同时看到两份互相矛盾的材料，并以旧的那份为准（"仍然是编码损坏的 map[...] 串"）。
- **用户影响**：用户"改材料 → 重试"这个最自然的修复动作**完全无效**，且没有任何界面提示"上下文里有两份材料"。
- **改进**：Pin 段（identity/fidelity/contract）变更时必须触发 **system head 全量重建**（现在是"追加"）；或对 `fidelity` 这类权威段做"最新版本覆盖 + 旧版本显式删除"，并在 delta 文本里写明"以下内容取代此前的同名段"。

#### P0-3 单轮硬预算（180s / 80k tokens / 8 steps）与"一轮写完全文"的目标结构性冲突
- **证据**：`internal/agent/harness.go:25-34`
  ```go
  MaxSteps: 8, MaxWallTimeSeconds: 180.0, MaxTokens: 80000, MaxCostUSD: 2.0
  ```
  事件日志：T1 `触发预算/熔断：max_wall_time budget reached (315.9s/180.0s)`；T2 `max_tokens budget reached (84890/80000)`；T4 `max_tokens budget reached (83922/80000)`。
  单是 T1 的"深度调研 68.7s + 并行起草 132.7s"就已 201s > 180s。
- **用户影响**：T1 因此没机会补第 4 章；T2 烧掉 84,890 tokens **一章都没写**；用户看到的是"已完成编排"，实际产出残缺。而且**没有任何接口能改这些预算**（`appcfg.Settings.MaxWallTimeSec=600` 是 00:39 新增、未被任何包引用、也不在运行中的二进制里）。
- **改进**：预算按"任务类型"分级（研究/起草/审校各自预算），起草轮次给到 ≥600s、≥200k tokens；`max_tokens` 用"剩余写作任务量"动态分配；预算耗尽时应把"未完成章节清单"作为结构化 TODO 返回给前端，而不是只回一句"已保留当前进展"。

#### P0-4 章节写作 output 上限 3,500 tokens，超限静默截断且无续写
- **证据**：`internal/swarm/workers.go:124` `req.MaxCompletionTokens = 3500`。
  实测 token 账本：`writer_method out=3500`、`writer_experiments out=3500×3`（3 次调用都打满）；第 4 章正文结尾就是半句 `…SemiGNN（92.18±`。
- **用户影响**：一章 3,500 tokens 只能写 1,300–1,700 中文字；一篇 10,000 字的论文，**每个长章节都会被截断**，而系统仍把状态标成 `drafted`。用户若不逐字读，根本发现不了。
- **改进**：按目标字数动态设置 `max_tokens`（或分段续写：检测 `finish_reason=length` 后自动续写并拼接）；落盘前做"以标点/句号结尾"的完整性校验，不完整则标记 `truncated` 并重试。

#### P0-5 无任何"空章节/过短章节"校验：13 字的章节被判为 drafted 并计入"完成 7/7"
- **证据**：T1 后 `experiments` 的 content 仅为 `## 4. 实验与结果分析`（13 字符），`status=drafted`、`word_count=13`；`draft_sections` 工具返回 `{"ok":true,"updated_sections":7}`（`internal/swarm/lead_tools.go:262`）；Lead 的最终回复宣称完成。
- **用户影响**：系统对"最重要的实验章一个字没写"给出了成功信号；导出 md 里第 4 章是**两个重复的 `## 4. 实验与结果分析` 标题**（section title + writer 自己写的标题），中间空无一物。
- **改进**：落盘校验最小字数（如 ≥ 目标字数 40%）与"不得只有标题"；`draft_sections` 返回值区分 `ok/empty/truncated`；`export` 前做一次结构门禁（空章、重复标题、图表引用覆盖率）。

### P1（显著降低质量或让用户走弯路）

#### P1-1 附件/参考文件上传能力完全缺失（仅有未接入的内部实现）
- **证据**：对 `POST /api/v3/attach/upload`、`/api/v3/attachments`、`/api/v3/upload`、`/api/upload`、`/api/v3/materials/attach` 全部返回 **404**；`internal/api/*.go` 中无 `ParseMultipartForm` / `FormFile`；`internal/attach/{store,extract,describe,types}.go` 在 00:39–00:42 由协作者新增，但**没有任何包 import 它**，且不在运行中的二进制里。
- **用户实际会怎么做**：只能把 PDF/Word 内容手工复制成纯文本粘进 `raw_materials` 一个字段（本验证即如此：16,288 字符）。
- **后果**：(a) 表格/公式在粘贴时丢失（markdown 表格能保留，PDF 复制常丢列）；(b) 无分文件、无页码、无来源标注，`[cite:doc]` 无法指向"用户自己的参考文件"；(c) 材料体积直接变成每轮 prompt 的固定开销（见 P1-2）。

#### P1-2 全量材料被注入**每一个** writer，token 成本随章节数线性膨胀
- **证据**：`internal/swarm/workers.go:115-128` `buildWriterRequest` 把 `in.RawMaterials`（全量 16,288 字符）原样放进 `UserInput`；实测 7 个 writer 各 **18,246 input tokens**（合计 127,722），而 Lead 侧同一份材料只给 3,600 字符。全流程 45 次调用共 **382,188 input + 57,914 output tokens**。
- **改进**：材料按章切片（实验章才需要表 1–6，方法章只需要公式与超参），或对材料做一次"结构化抽取"生成紧凑 facts 卡（数字清单 2–3k 字符）后再注入。

#### P1-3 数值一致性审计既漏报又误报
- **证据**：`internal/publish/consistency.go:17` 只匹配"词 + 百分比"：
  ```go
  var pctPattern = regexp.MustCompile(`([A-Za-z0-9_\p{Han}]{2,16})\s*(?:=|is|of|为|达到|提升)?\s*(\d+(?:\.\d+)?%)`)
  ```
  - **漏报**：主结果 `96.42±0.31`、`1.38M`、`13.9ms`、κ 等**非百分比数字完全不在审计范围**——而这些正是论文最需要保真的数字。
  - **误报**：本项目 `consistency_issues` 只有 2 条，且都是把材料内部"同一指标不同轮次/不同比例"的值当成矛盾：
    `精度: 91.2% / 96.8% / 97.9% / 98.1% / 98.3% (raw_materials)`、`覆盖: 41.3% … 84.7% (raw_materials)`。
- **用户影响**：审计面板给出"发现 2 项数值差异"，用户点开发现是自己材料里本来就应该不同的数 → 学会忽略审计；真正的数字漂移（如把 96.42 写成 96.24）不会被发现。
- **改进**：以"指标 × 数据集 × 设定"三元组为键做结构化比对；把 `均值±标准差`、κ、参数量/FLOPs/时延纳入模式；对材料内部的多值序列按"轮次/比例"维度分组，避免跨设定比对。

#### P1-4 上下文预算无法设为 1,000,000（无接口、字段失效、1M 实现未接入）
- **证据**：
  1. `GET /api/v3/context?project=paper_e2e_01` → `budget_tokens: 98304`、`window_tokens: 131072`（= 0.75 × 131072，见 `internal/swarm/context.go:28,47-58`）。
  2. 无设置接口：`GET/POST /api/v3/settings` → **404**；`/api/v3/*` 里没有任何写 `context_window` 的 handler。
  3. 我手工在 `projects/paper_e2e_01/inputs/inputs.json` 写入 `"context_window": 1000000`（这是唯一的字段入口），跑完一轮后 `budget_tokens` **仍是 98304**：因为 `contextPolicyFor` 只在 `state.WindowTokens <= 0` 时才读该字段（`internal/swarm/context.go:72-87`），而 `ContextState.WindowTokens` 在第一轮就被持久化成 131072 → **字段永久失效**。
  4. `internal/appcfg/settings.go` 里有 `ContextWindowTokens int // 默认 1,000,000` + `Default()` 返回 `1_000_000`，但全仓库**没有任何包 import appcfg**，且该文件是 00:39 新增、不在运行中的二进制里 → 纯 WIP/死代码。
- **用户影响**：长文写作（10k+ 字 + 大材料）在 98,304 tokens 的阈值下会触发压缩；用户看到"上下文预算"却无处可调，即使手改文件也无效（sticky state）。
- **改进**：把 `context_window` 接到设置接口并**优先于**持久化 state（或提供 reset）；或直接接入 `appcfg` 的 1M 默认值。

#### P1-5 "记住这个写作套路"只进 Lead 提示，不进正文 writer 提示 → 对正文无效
- **证据**：
  - `POST /api/v3/memory/rule` 成功（`rule_id=mem_d51efd0582`，`total_rules=2→3`），存于 `projects/.long_term_memory.json`（`internal/ctxeng/memory.go`）。
  - Lead 侧确实注入：`prompt_log` 中可检索到 `写作套路` 与 `图表（图1-图5…`（`prompt.go:114-119` 的 `memory` Pin 段）。
  - **writer 侧没有**：`buildWriterRequest`（`workers.go:115-128`）的 `SystemInput` 只有 `profile.FormatPromptBlock(effProf)` + 固定句，`UserInput` 只有 Title/Mode/Instruction/Outline/Materials/Cards/Target Section，**没有任何 memory 字段**。
  - 另有一条路径是有效的：Lead 的 `save_writing_preference` 会把规则写进 `profile.CustomRules`（`lead_tools.go:138-169`），从而通过 `ProfBlock` 进入 writer——实测 T1 的"图表引用规则"确实进了 `bb.profile_override.custom_rules`；但 `POST /api/v3/memory/rule` 这条"记忆面板"路径**不写 profile**，所以不进 writer。
- **用户影响**：用户在记忆面板里设置的"写作套路"对正文不起作用，只在聊天里生效；两条入口（记忆面板 vs 对话"记住…"）行为不一致。
- **改进**：`memory/rule` 同时写入 profile.CustomRules（或在 writer 提示里加 `<Memory_Rules>` 段），并让 writer 提示的 instruction 显式包含"写作套路"。

#### P1-6 新建项目继承模板里的旧 topic/language，与用户输入的中文题目冲突
- **证据**：新建 `paper_e2e_01` 后 `inputs/inputs.json` 内容为
  ```
  "topic": "Physics-Informed State Projection: A Trajectory-Based Spatiotemporal Kernel Method for Scalable Traffic Forecasting",
  "language": "English"
  ```
  来源：仓库根 `inputs/inputs.json`（项目模板，mtime 00:03）就是这篇交通预测论文的配置，`paths` 新建项目时整目录复制。
  同时 `POST /api/v3/materials` 只写 `title` 与 `raw_materials`，**不回写 topic/language**；骨架章节标题也生成为英文 `Abstract / 1. Introduction / …`，而正文最终是中文。
- **用户影响**：如果用户走旧流水线（v2 workflow，`internal/workflow` 会读 `st.Topic/st.Language`），会得到"题目是中文、内容按英文/交通预测题目生成"的错位结果；v3 路径目前忽略这两个字段，属于"侥幸没炸"，但数据本身已经不一致，导出/元数据会带错。
- **改进**：`project/open` 时用空模板（topic/language 留空），`materials` 写入时同步 `topic=title` 与 `language`（从用户消息或显式字段推断）。

#### P1-7 Lead 在 T2 把 80k token 预算全部花在"读和搜"上，一章未写
- **证据**：T2 plan 只有 `按需读取章节×2 / 检索本地知识库×4 / search_claims / search_past_decisions / 持久化写作规范 / 汇总并回复`，`max_tokens budget reached (84890/80000)`；8 步里没有一次 `draft_sections`。根因是每步都把完整历史 + 32k 字符系统提示重发（无 prompt 级缓存/无 delta 复用），单步 ~10k tokens。
- **改进**：给 Lead 加"本轮目标检查点"（如"未产出正文前禁止超过 N 次检索"）；对 `query_knowledge_base` 结果做去重与截断；把"检索预算"和"写作预算"分账。

### P2（体验/健壮性问题）

#### P2-1 `project` 字段缺失时静默落到全局 active project（跨项目污染风险）
- **证据**：`internal/api/v3_handlers.go:24-30` `resolveStudioProject`：`if s == "" { s = paths.GetActiveProjectName() }`。所有 `/api/v3/*` POST 都走这个回退；`/api/project/open` 又会修改全局 active project。
- **实测**：我在 00:40:40 打开 `paper_e2e_01` 后，它立即成为全局 active project——另一个并发审计员的任何"漏传 project"的写请求都会落进我的项目。
- **建议**：写操作缺 `project` 时返回 400，而不是回退；或要求 `X-Project` header。

#### P2-2 `materials` 接口对非字符串 `raw_materials` 静默存成 `map[...]` 乱码
- **证据**：我在第一版客户端脚本里把 PowerShell 读到的文件对象直接序列化，`raw_materials` 变成 JSON 对象；服务端 `asStr()`（`internal/api/helpers.go:91-99`）对 map 执行 `fmt.Sprintf("%v")`，于是 `bb.RawMaterials` 被存成
  `map[PSChildName:paper-e2e-fixture.md PSDrive:map[Credential:... ...]]`（41,017 字符），**接口返回 `ok:true`**，没有任何告警。
- **影响**：用户/第三方脚本一旦传错类型，材料被静默替换成乱码，且这一轮的初稿全部 `【待补充】`（T1 实测 13 处）。
- **建议**：`raw_materials` 必须是 string，否则 400；`asStr` 对 map/slice 直接报错；写入后做"长度/可读性"校验并回显前 200 字符让用户确认。

#### P2-3 导出重复章节标题
- **证据**：T1 导出的第 4 章为
  ```
  ## 4. 实验与结果分析
  ## 4. 实验与结果分析
  ```
  writer 被要求"不要重复顶层标题"（`workers.go:122`），但它输出了标题；`publish.ExportMarkdown` 又渲染一次 section title，无去重。
- **建议**：导出前剥离与 section title 完全相同的首行标题。

#### P2-4 章节结构不一致（只有第 2 章有子节）
- **证据**：`## 2. 相关工作` 下有 `### 2.1/2.2/2.3`，其余章无子节；第 4 章 T4 后才有 `### 4.1/4.2`（且是 writer 自行发挥）。原因是每章 writer 独立生成、没有统一的 section 级 outline 约束（`formatOutlineForPrompt` 只给章级标题）。
- **建议**：`update_outline` 支持子节，并把子节骨架下发给 writer。

#### P2-5 记忆规则存在单个全局文件里，读取端不按项目过滤
- **证据**：长期记忆存于 `projects/.long_term_memory.json`（`internal/ctxeng/memory.go`，`NewLongTermMemoryStore("")` 固定该路径），`source_project` 只做标注不做过滤。本轮 `GET /api/v3/memory?project=paper_e2e_01` 返回的 3 条规则恰好都来自本项目（`source_project=paper_e2e_01`），**未观察到实际串味**，但代码层面所有项目共享同一存储与同一注入路径（`renderLongTermMemory()` 无项目参数）。
- **建议**：`memory` 读取默认按 `source_project ∈ {本项目, global}` 过滤。

---

## 5. 专项问题答复

### 5.1 附件能力：**不存在**
- 除 `raw_materials` 外没有任何上传接口/字段（见 P1-1 的 404 证据）。
- 用户实际做法：手工复制粘贴为纯文本；本验证材料 16,288 字符（≈41 KB UTF-8）就是粘贴形态。
- 后果：① 表格/公式/图片说明易丢；② 无法"按文件引用"；③ 材料体积 = 每轮固定 token 开销（P1-2）；④ 无"材料版本/来源"管理，用户改材料只能整段重贴（且旧版仍留在上下文里，见 P0-2）。

### 5.2 上下文预算：**98,304，无法设成 1,000,000**
- `budget_tokens = 98304`（`window_tokens=131072`，`output_reserve=8192`，`headroom=9175`，drafting 阈值比 0.75）。
- 无任何接口可改（`/api/v3/settings` 404）；唯一字段 `inputs.json:context_window` 因 `ContextState.WindowTokens` 已持久化而**失效**（实测写入 1,000,000 后仍为 98,304）。
- `internal/appcfg/settings.go` 的 1M 默认值未接入（未被 import、且是 00:39 新增、不在运行二进制中）。

### 5.3 记忆/写作套路：**部分生效**
- 能存：`POST /api/v3/memory/rule` → `ok:true`，落 `projects/.long_term_memory.json`，`GET /api/v3/memory` 可读回。
- 能注入 **Lead** 提示：`prompt.go` 的 `memory` Pin 段，实测 `prompt_log` 中可检索到规则原文。
- **不能注入 writer**：`buildWriterRequest` 无 memory 参数 → 对正文写作无约束（P1-5）。
- 有效替代路径：对话里说"记住…"→ Lead 调 `save_writing_preference` → 写 `profile.CustomRules` → 经 `ProfBlock` 进 writer（实测生效）。

### 5.4 流水线性质：**仍然是"每章一个固定提示词"的并行流水线**
- **v3 路径（当前主路径）**：
  - `internal/swarm/lead.go:198` `for step := 0; step < 8` —— Lead 一轮最多 8 步；
  - `internal/swarm/lead_tools.go:59` 工具 `draft_sections(section_ids, instruction)` → `internal/swarm/workers.go:130 RunParallelDraftSwarm`；
  - `internal/swarm/workers.go:115 buildWriterRequest`：**一个固定 system 模板 + 一个固定 user 模板**，`SystemInput = ProfBlock + "You are drafting or revising one academic paper section..."`，`UserInput` 固定 8 段（Title/Mode/Instruction/Full Outline/RawMaterials/PaperCards/Target Section/Existing Draft）；
  - 并发信号量 `sem := make(chan struct{}, 3)`（`workers.go:177`），每章一个 goroutine、一次 LLM 调用；
  - **没有**把"已写章节正文/摘要"传给后续章节（`formatOutlineForPrompt` 只有 `id/title/status/word_count`），跨节一致性只能靠 `bb.Handoffs` 的 200 字摘要，而 handoff 并不进入 writer 提示。
- **v2 路径（旧 workflow，仍在仓库里）**：
  - `internal/workflow/nodes_draft.go:554` `prompts.Render("writer", …)`、`:168 prompts.Render("planner", …)`、`:305 "chapter_opening_writer"`、`:488 "zero_chapter_writer"`；
  - 模板在 `internal/prompts/templates_draft.go`（`TemplatesEN["writer"]` 等），`prompts.Render(name, vars)` 只做 `${var}` 替换（`internal/prompts/render.go:7-23`）；
  - 即"每个子节一个固定模板"，`planner` 先给 `paragraph_blueprints`，`writer` 再按 blueprint 填——比 v3 多一层规划，但**同样是固定模板流水线**。
- 值得注意：`internal/writer/agent.go:65` 里写着 "You do NOT receive a fixed 'write section X' template"，但该包是 00:44–00:45 新增、**未接入**（git untracked，运行二进制不含）。

**由此产生的具体问题**：
| 问题 | 表现 | 证据 |
|---|---|---|
| 长文一致性 | 第 2 章有子节、其它章没有；讨论章的消融结论在第 4 章不存在 | 3.1/3.4 节 |
| 跨节衔接 | 只有 `Outline` 标题+字数可见，无法引用前文术语/符号 | `formatOutlineForPrompt`（`workers.go:535`） |
| 图表引用 | 图 2–5、表 2–6 零引用；无覆盖率校验 | 3.3 节 |
| 重复劳动 | 7 个 writer 各自重读全量材料（18,246 input tokens × 7） | token 账本 |
| token 浪费 | 382k input / 58k output 换 10,713 字（且不完整） | 第 6 节 |

---

## 6. 初稿统计

| 指标 | 数值 |
|---|---|
| 初稿字数（7 章 word_count 之和） | **10,713** 字 |
| 其中第 4 章 | 1,668 字（应为 ~3,000，且截断） |
| 端到端耗时 | 00:41:14 → 00:57:38，**约 16.4 分钟**（4 轮对话，其中 3 轮被预算熔断） |
| LLM 调用次数 | **45**（lead_architect 17、paper_reader_worker 19、writer 9） |
| 输入 tokens | **382,188** |
| 输出 tokens | **57,914** |
| 费用 | $0（同济校内免费额度） |
| 产出 | `projects/paper_e2e_01`（7 章 + 20 篇 PaperCard + 7 个 handoff + 112 个 RAG chunk） |
| 材料消耗 | 16,288 字符（41 KB） |

对比：同一材料若按"逐节人工驱动"（每轮只写 1 节，如 T4）单章约 43s / 44,773 input tokens——即"系统可用"但"不省事"。

---

## 7. 改进优先级建议

1. **（P0）材料保真链**：fidelity 段取消 3,600 字符硬截断 + 材料结构化分块 + `read_materials` 工具；Pin 段变更必须全量重建系统头（P0-1、P0-2）。
2. **（P0）写作预算与截断**：起草轮 ≥600s/≥200k tokens；writer `max_tokens` 按目标字数动态化并支持"截断续写"；落盘做完整性校验（P0-3、P0-4）。
3. **（P0）结构门禁**：空章/过短章/重复标题/图表引用覆盖率四项导出前校验，不通过则返回结构化缺口清单而不是"已完成"（P0-5）。
4. **（P1）附件**：把 `internal/attach` 接成 `/api/v3/attachments`（multipart 上传 + 解析 + 分块入 RAG），writer 按需检索而不是全量注入（P1-1、P1-2）。
5. **（P1）审计**：数值审计改为结构化三元组比对（指标×数据集×设定），覆盖 `±std`/κ/参数量/时延（P1-3）。
6. **（P1）上下文**：`context_window` 接设置接口并优先于 sticky state；或接入 `appcfg` 1M（P1-4）。
7. **（P1）记忆**：`memory/rule` 与 `save_writing_preference` 统一写入 profile，writer 提示增加 memory 段（P1-5）。
8. **（P1）项目模板**：新建项目用空模板，`materials` 同步 topic/language（P1-6）。
9. **（P2）**：写接口强制 `project`、`raw_materials` 类型校验、导出标题去重、子节 outline、记忆按项目过滤。

---

## 8. 证据索引

| 主题 | 位置 |
|---|---|
| Lead 材料截断 | `internal/swarm/prompt.go:101-105`（`truncateRaw(bb.RawMaterials, 3600)`） |
| 提示增量只追加 | `internal/swarm/context.go:357-370` |
| 硬预算 | `internal/agent/harness.go:25-34` |
| Lead 步数上限 | `internal/swarm/lead.go:198` |
| writer 固定模板 | `internal/swarm/workers.go:115-128`（`MaxCompletionTokens=3500`） |
| 并行起草 | `internal/swarm/workers.go:130-286`（`sem` 并发 3） |
| outline 只给标题 | `internal/swarm/workers.go:535-541` |
| 数值审计正则 | `internal/publish/consistency.go:17` |
| 上下文策略 | `internal/swarm/context.go:28,69-106` |
| 1M 设置（未接入） | `internal/appcfg/settings.go:23,55` |
| 附件实现（未接入） | `internal/attach/{store,extract,describe,types}.go` |
| v2 固定模板 | `internal/prompts/templates_draft.go`、`internal/workflow/nodes_draft.go:168,305,488,554` |
| 新 writer（未接入） | `internal/writer/agent.go:65` |
| project 回退 | `internal/api/v3_handlers.go:24-30` |
| asStr 宽松转换 | `internal/api/helpers.go:91-99` |
| 项目模板 | 仓库根 `inputs/inputs.json`（topic=Physics-Informed…, language=English） |
| 运行态证据 | `projects/paper_e2e_01/v3_events.jsonl`（3 次预算熔断）、`completed_history/token_usage.json`（45 次调用明细）、`completed_history/traces.jsonl`（59 spans） |
| 导出副本 | `.kilo/reports/_tmp_paper_e2e_01_final.md` |

---

## 9. 材料自洽性核对（fixture 第 11 节）

已逐项验算，全部一致（供 lead 抽查）：

- 提升量：96.42−92.18=**4.24**；97.15−93.77=**3.38**；90.58−84.06=**6.52** ✓
- 达成率：96.42/98.31=**98.1%**；92.18/98.31=**93.8%** ✓
- 消融 Δ 之和：3.37+2.71+2.16+1.84+1.59+1.30+0.98=**13.95**；Full−WDCNN=96.42−88.31=**8.11** ✓
- 效率比：1.38/1.24−1=**11.3%**；0.457/0.412=**1.11×**；(15.3−13.9)/15.3=**9.2%**；13.9/12.7−1=**9.4%**；42/31−1=**35.5%** ✓
- 标签比例：10%→1% 降幅 96.42−88.74=**7.68**、92.18−83.20=**8.98**、88.31−74.35=**13.96** ✓；相对增益 5.54/4.24/3.15 ✓
- 伪标签纠错 1187/7560=**15.7%** ✓
- 数据集划分：CWRU 12000×(70/10/20)=8400/1200/2400 ✓；PU 24000→16800/2400/4800 ✓；TEP 10500→7350/1050/2100 ✓
- κ 与 Acc 自洽（按类别数反推 p_e，κ 略低于平衡假设，符合类别不均衡叙事）✓
