# ThesisLoom

ThesisLoom 是一个面向论文写作的本地化人机协作系统。它不是“一次性生成全文”的黑盒工具，而是一条可观察、可暂停、可恢复、可人工决策的写作工作流。

本 README 面向首次接触 ThesisLoom 且只使用 release 安装包的用户。

## ThesisLoom 能做什么

1. 组织论文写作流程：从前置准备、写作到审稿改写，全流程可追踪。
2. 支持输入大量异构资料：已有正文、笔记、相关工作、写作偏好、改稿要求都可纳入同一项目。
3. 自动生成草稿并分节推进：按章节和小节逐步写作，避免一次性失控输出。
4. 生成时动态决策上下文：按当前阶段和目标节点挑选最相关信息，而不是无差别拼接全文上下文。
5. 支持人工介入关键决策：例如是否开启检索、是否进入下一轮审稿。
6. 保留断点和过程记录：中断后可继续，不必从头重来。
7. 支持自定义写作与修改要求：可分别配置全局写作偏好与审稿改写指令。

## ThesisLoom 的优势

1. 可控：关键环节由你确认，而不是全自动“跑到底”。
2. 可恢复：基于 checkpoint 自动续跑，适合长时任务。
3. 可观测：当前阶段、节点、待操作动作、日志都可查看。
4. 上下文更高效：通过动态上下文选择，减少无效上下文长度，突出高价值信息。
5. 质量更稳定：在更短上下文内保留关键信息，提高生成质量与一致性。
6. 本地运行：数据与流程在本机执行，便于隐私与项目隔离。

## 适合谁使用

1. 需要结构化推进论文写作的研究生、科研人员。
2. 需要在自动化与人工把控之间取得平衡的写作者。
3. 希望使用桌面安装包直接开始，而不想先搭建开发环境的用户。

## 下载即用：一个 exe，双击启动

从 [Releases](https://github.com/ranranxuejie/ThesisLoom/releases) 下载 `ThesisLoom.exe`（约 12 MB），双击即可：

1. 自带图标与原生窗口（WebView2），不弹浏览器、不需要装 Python/Node。
2. 首次启动自动在 `%LOCALAPPDATA%\ThesisLoom\workspace` 建工作区；放在含 `projects/` 的目录旁则直接用该目录。
3. 后端（Go 单文件）与前端（静态资源）全部内嵌在 exe 里，随进程启停，端口自动挑空闲的。
4. 想确认能否启动：`ThesisLoom.exe --smoke-check` 会打印 `{"ok":true,"port":...}` 后退出。

## 双模型指挥：贵的做规划，便宜的做执行

顶栏点模型 chip 打开「模型分工」面板：

![模型分工面板](docs/images/ui-model-picker.png)

| 角色 | 负责什么 | 建议选择 |
| :--- | :--- | :--- |
| **规划模型**（planner） | 拆解任务、决定调哪个工具、写计划、和用户对话、审稿判断 | 能力强但贵的模型（如 DeepSeek-V4.1-Flash / Claude Opus） |
| **执行模型**（executor） | 按已经拆好的精准指令干活：逐节写作、局部改稿、图表、卡片抽取、上下文压缩 | 便宜且听话的模型（如 Qwen3.8-Flash-Next / GLM-5.3-Flash） |

机制要点：

1. 兜底链 `执行模型 → fast_model → 规划模型`，没配执行模型时行为与旧版一致。
2. 规划模型只处理「决策」；一旦决定调用 `draft_sections` / `propose_section_patch`，具体长文生成交给执行模型，账单可省一个数量级。
3. 面板里直接拉取当前 `base_url + key` 下的可用模型列表，选中即保存到项目 `inputs.json` 与全局 profile。
4. 右栏「上下文」页与顶栏会分别显示两个模型的调用次数与 token 用量，方便核对「贵的只用在刀刃上」。

## 工作流原理（可视化）

主阶段为：

pre_research -> drafting -> review_pending -> reviewing -> done

对应的执行逻辑可以理解为下面这张图：

```mermaid
flowchart TD
	A[启动/恢复] --> B[pre_research\n题目与检索前置]
	B --> C[drafting\n写作主阶段]
	C --> C1[node_architect\n生成论文架构]
	C1 --> C2[node_architecture_review\n架构审查]
	C2 -->|通过或人工放行| C3[node_image_planner\n图片规划]
	C3 --> C4[node_planner/header/opening/writer\n按章节与小节写作]
	C4 -->|正文完整| D[review_pending\n等待进入审稿]
	D -->|enter_reviewing| E[reviewing]
	E --> E1[node_overall_review]
	E1 --> E2[node_major_review]
	E2 -->|通过| F[done]
	E2 -->|未通过| E3[node_rewrite\n按子节改写]
	E3 --> E4[confirm_next_review_round]
	E4 -->|继续| E1
	E4 -->|停止| F
```

## 核心设定（架构输出与审稿循环）

### 1. 架构输出到底是什么

1. node_architect 会生成结构化 outline，而不是一段自由文本。
2. 每个大章节会带 writing_order，保证后续写作顺序可控。
3. 每个子节会带 sub_chapter_id，后续 writer/rewrite 用它精确定位改写目标。
4. node_architecture_review 会给出 issues、summary、improvement_actions。
5. 只要存在 high 严重问题就不会自动通过；仅中低优问题可人工 set_architecture_force_continue 放行。
6. 架构审查有轮次上限，最后一轮会自动采纳结果，避免架构阶段无穷循环。

### 2. 审稿循环是怎么设计的

1. 进入 reviewing 前，必须先经过 review_pending 的人工确认 enter_reviewing。
2. 每一轮固定顺序：overall_review -> major_review -> rewrite(按子节) -> 人工确认下一轮。
3. 每轮会输出 review_round_*.json 审稿报告，并保存版本化快照，方便回看和回滚。
4. 如果审稿未通过但没有返回可改写子节，会提前结束，避免空转。
5. 系统审稿安全上限固定为 20 轮，超过后停止自动循环并等待人工复核。

### 3. 可恢复与人工决策机制

1. 启动默认可暂停，继续时从 checkpoint 恢复，不会无脑从头重跑。
2. 关键节点持续写入 runtime、events、checkpoint，前端可实时看到状态。
3. 出现 pending action 时必须人工选择，流程才会继续推进。

## 实现逻辑（简要）

1. 桌面端启动后自动拉起本地后端。
2. 后端同时运行 API 服务和 workflow 状态机线程。
3. workflow 按阶段执行，并在关键节点写入 checkpoint、runtime、events。
4. 在每个节点执行前，系统按任务目标动态选择上下文来源（已写内容、输入资料、改稿要求等），优先注入高价值信息。
5. 前端持续读取状态；当出现 pending action 时，你在界面点选动作，后端继续执行。
6. 暂停后会在安全节点停下，继续时从最近 checkpoint 恢复。

## Release 版本快速开始

1. 从 Releases 下载并安装 Windows 安装包（msi 或 exe）。
2. 启动 ThesisLoom 桌面程序。
3. 在输入页填写主题、语言、模型和密钥配置。
4. 点击继续，按界面提示完成前置确认。
5. 在流程页观察执行进度，并在待确认节点进行人工决策。

## 本地源码运行（无需打包）

如果你不需要 MSI/EXE，只想在本地直接运行代码，推荐下面两种方式。

### 方式 A：Go 后端 + Vite 前端（推荐调试）

1. 准备 Go 工具链（Go 1.24+，无第三方 Go 依赖，仅使用标准库）。
2. 启动后端（仓库根目录执行）：

```powershell
go run ./cmd/thesisloom --no-ui --host 127.0.0.1 --port 18765
```

3. 启动前端（新开终端，`desktop_ui` 目录执行）：

```powershell
npm.cmd install
npm.cmd run dev -- --host 127.0.0.1 --port 1510
```

4. 浏览器打开 `http://127.0.0.1:1510`；或直接编译单文件可执行程序：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build_go_exe.ps1
.\dist\ThesisLoom.exe
```

说明：前端默认请求后端 `http://127.0.0.1:18765`，与上述命令一致；`ThesisLoom.exe` 已内嵌前端静态资源与默认模板。

### 方式 B：Tauri 开发模式（桌面窗口）

1. 先准备 Rust 工具链（需可用 `cargo`）与 Go 工具链。
2. 先构建 Sidecar 后端，再启动 Tauri：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build_go_exe.ps1
cd desktop_ui
npm.cmd install
npm.cmd run tauri dev
```

该模式用于本地桌面调试，不会生成安装包。

### 常见问题

1. 端口被占用：请先释放 `18765`（后端）和 `1510`（前端），或改命令中的端口并保持前后端一致。
2. 前端连不上后端：确认后端日志出现 `Backend running at http://127.0.0.1:18765`。
3. 流程默认暂停：这是预期行为，需在前端点击继续后才会进入实际节点执行。

## README 与 docs 的分工

1. README：面向新用户与 release 使用场景，只保留上手必需信息。
2. docs：面向深入理解和开发参与，包含架构、状态机细节、构建打包等内容。

推荐继续阅读：

1. docs/workflow_stage_architecture.md
2. docs/build_and_package.md


---

## v2.0 Agentic Go 架构升级总览

ThesisLoom v2.0 后端已全面迁移为零外部依赖的纯 Go 实现（编译为原生单文件 `.exe`），在保留确定性五阶段状态机（`internal/workflow`）与 HITL 审批主干的基础上，提供五大生产级 Agent 能力：

```mermaid
flowchart LR
    W["internal/workflow\n确定性状态机 + HITL + Mid-Run Reconciler"] --> P1["pre_research\nResearchAgent 多轮自主调研"]
    W --> P2["drafting\nConstraintLedger + ArtifactOffloader + CitationVerifier"]
    W --> P3["reviewing\nReviewVerifierAgent 跨节证据核查"]
    P1 & P3 --> AL["internal/agent\nLoop Orchestrator + Harness (预算/去重/振荡/熔断/沙箱)"]
    AL --> TL["internal/tools & internal/mcp\nSchema Registry / 并发 Executor / stdio & SSE"]
    P1 & P2 & P3 --> RAG["internal/rag\n父子切分 + BM25/Dense RRF + CitationVerifier"]
    W & AL & TL & RAG --> OBS["internal/observability & internal/eval\nTrace/Span 瀑布流 + Eval 消融评测"]
```

### v2.0 开发者命令

```powershell
# 1. 运行全量单元测试与集成测试
go test -v ./...

# 2. 编译独立 .exe（ThesisLoom.exe / ThesisLoomBackend.exe / ThesisLoomCLI.exe）
powershell -ExecutionPolicy Bypass -File .\scripts\build_go_exe.ps1

# 3. 运行 12 组跨学科课题三阶段消融评测（Baseline vs V1 vs V2 + 故障注入）
.\dist\ThesisLoomCLI.exe --eval

# 4. 启动标准 MCP Server（支持 stdio 或 SSE，暴露学术检索与本地 Hybrid RAG 工具）
.\dist\ThesisLoomCLI.exe --mcp --transport stdio
.\dist\ThesisLoomCLI.exe --mcp --transport sse --host 127.0.0.1 --port 18770
```

---

## v3.1 Agent Studio（当前界面）

v3.1 把桌面端重构为「三栏 + 状态栏」的 Agent 工作台，参考 Codex Desktop、Google Antigravity、DeepSeek Harness、Cursor 3、Claude Desktop 的共识布局：

```text
┌ 顶栏：项目 ▸ 论文标题 ▸ 阶段 │ ⌘K │ 模型 │ 主题 │ 窗口控制 ──────────────┐
├ 图标栏 ┬ 左栏：项目列表 + 本会话资产 ┬ 中栏：对话流 / 画布 / 证据 / 审稿 / 导出 ┬ 右栏：Run Console ┤
│ 52px   │ 264px                      │ 自适应（工具调用内联在对话流里）        │ 344px            │
│        │ 搜索 / 新建 / 相对时间       │ 思考折叠 · 工具卡片 · Diff 决策         │ 计划/智能体/上下文/记忆/轨迹 │
└────────┴────────────────────────────┴─────────────────────────────────────────┴──────────────────┘
└ 状态栏：运行状态 · 阶段 · 上下文占用 · 成本 · 工具/重试/压缩 · trace · SSE ─────────────┘
```

### 交互要点

1. **工具调用默认单行折叠**：状态图标 + 工具名 + 参数摘要 + 耗时 + 重试徽章，点击展开参数 JSON / 输出预览 / 产物句柄 / 错误。
2. **思考过程默认折叠**为「思考过程 · N 字」，展开看完整推理。
3. **Diff 内联决策**：待审补丁在中栏顶部横幅提示，到画布逐条 Accept / Reject，采纳后自动写入情景记忆。
4. **右栏实时面板**：计划进度、子智能体当前工具与耗时、上下文水位与压缩统计、长期/情景记忆、trace 瀑布流。
5. **快捷键**：`Ctrl/⌘+K` 命令面板、`Ctrl/⌘+B` 收起左栏、`Ctrl/⌘+J` 收起右栏、`Ctrl/⌘+1..5` 切视图、`Esc` 关闭面板。
6. **窄屏**：≤1180px 右栏转为抽屉、≤900px 左栏转为抽屉，默认收起不遮挡对话。
7. **视觉验收模式**：`http://127.0.0.1:1510/?preview=1` 用固定 fixture 点亮全部面板，无需模型 key。

### 本轮补齐的 Agent 能力

| 能力 | 实现 | 关键参数 |
| :--- | :--- | :--- |
| 重试 | LLM 指数退避 + fallback；只读/幂等工具工具级重试；**轮级 regenerate**（`/api/v3/chat/retry`） | 模型 2 次 / 工具 2 次；退避 400ms×2ⁿ |
| 检索 | 项目级 Hybrid RAG（BM25 + Dense + RRF）懒加载缓存；`query_knowledge_base` 工具；写作前按 query 注入证据 | top-k 5；父子分块 |
| 上下文管理 | `ConstraintLedger` 钉住红线（论点/术语/否定约束/定稿摘要）永不压缩；章节正文外置句柄 + `read_draft_section` 按需读取 | pinned 块固定置顶 |
| 定期压缩 | 65% 水位自动分层压缩（pinned + 摘要 + 最近 4 轮），压缩后实体回填校验；连续失败回退确定性摘要 | 水位 0.65 / keep 4 / 预算 24k |
| 记忆 | 短期=窗口+压缩；工作=黑板；长期=确认偏好（冲突消解、拒绝猜测词）；情景=决策+反馈按相似度召回 | 注入 12 条长期 / 3 条情景 |
| 防失控 | 指纹去重、A→B→A 振荡拦截、单工具连败 3 次熔断、全局连败 4 步中断、步数/时长/token/成本预算 | 复用 `internal/agent.AgentHarness` |
| 引用核验 | `[cite:key]` 确定性核验，幽灵引用与不忠实断言落盘并在画布展示 | 每节一份 `citation_reports` |
| 可观测 | 每轮 `trace_id`，span 瀑布流（LLM/工具/RAG/智能体/护栏）进右栏「轨迹」 | `completed_history/traces.jsonl` |

### 新增/扩展 API

| 方法 | 路径 | 说明 |
| :--- | :--- | :--- |
| GET | `/api/v3/workspace` | 项目列表带元信息；黑板含 plan/subagents/context/harness/episodic/citations |
| POST | `/api/v3/chat/retry` | 轮级重试：丢弃最后一条 assistant 回复并重跑 |
| GET | `/api/v3/memory` | 长期记忆规则 + 情景记忆 |
| POST | `/api/v3/memory/rule` | 写入确认规则（冲突消解、拒绝猜测词） |
| POST | `/api/v3/memory/delete` | 删除规则 |
| GET | `/api/v3/context` | 上下文指标 + 约束台账 + 外置句柄 |
| GET | `/api/v3/traces` | 按项目 / trace_id 取 span 瀑布流 |

设计文档：`docs/superpowers/specs/2026-12-16-thesisloom-agent-studio-design.md`；页面导览：`docs/ui_page_guide.md`。

### 配色规范（UI 开发必读）

界面已统一为「黑白灰 + 单一墨蓝强调色 + 唯一安全例外红」。**新增或修改任何组件前先读 [`docs/color-system.md`](docs/color-system.md)**：

- 唯一色值来源：`desktop_ui/src/tokens.css`；组件里禁止 magic hex / `color-mix()` / 第二套状态色。
- 强调色只允许出现在：发送按钮、进度填充、运行中指示点、选中 Tab 下划线、焦点环、可点文本 / 链接。
- 运行 `cd desktop_ui && npm run check:colors` 做 token、magic hex 与对比度守卫；`npm run build` 已自动前置该检查。
- 默认主题为暗色；亮色主题与暗色共用同一套语义 token。

### 界面动效（克制版）

只选了 6 个动效，全部控制在 140–260ms，且都服务于「有缓冲、有层次」而不是炫技：

| 动效 | 用在哪 | 参数 |
| :--- | :--- | :--- |
| 缓动 | 全局过渡 | `cubic-bezier(0.22, 1, 0.36, 1)` |
| 视图切换（淡入 + 上浮 + 2px 模糊消除） | 中栏切页 260ms；右栏切 tab 200ms | `translateY(8px)` |
| 交错 | 计划/智能体/任务/记忆/轨迹列表、对话消息 | 每项 +18ms，最多叠加 8 项 |
| 弹簧按压 | 按钮、标签、项目行 | `scale(0.965)`，120ms |
| 揭示 | 模态框、命令面板 | 缩放 0.985→1 + 上浮 |
| 平滑滚动 | 右栏与画布滚动容器（对话流保持跟手） | — |

未采用：视差、跑马灯、横向滚动、固定式滚动叙事、图片序列、乱序解码等营销页动效；`prefers-reduced-motion` 下全部关闭。

---

## v3.2 PaperHarness：DSH 级 harness + 论文级确定性

读懂了本机安装版 DeepSeek Harness（`app.asar` 源码）之后，v3.2 把它的 harness 工程结论逐条对齐，再用论文写作的确定性把通用 Agent 做不到的事做掉。

### 对齐 DSH 的六个机制

| 机制 | DSH 的做法（实测参数） | ThesisLoom v3.2 |
| :--- | :--- | :--- |
| 分节提示 | 段按 order 排序、只追加变化段、压缩后重建 system head、tool guidance 随工具可见性出现 | `prompt.go`：10 个固定 order 段 + 段级 digest 增量提交 + 压缩后 epoch 失效强制重建 |
| 压力式压缩 | `floor(min(W×0.8, W−O−B))`、headroom 65536、`retainRatio 0.16`、先裁剪再摘要 | `context.go`：同公式，按模式 0.80/0.75/0.72，`B=min(65536, W×7%)`，保留尾部 16% |
| 零成本裁剪 | 工具结果 >8192 字符 → head 4096 + 标记 + tail 1024 | `pruneToolResults`：同参数，裁剪后重估，未超阈值就不调 LLM |
| 收件箱插话 | steer 下一步生效 / queue 下一轮 / interrupt 打断 | `inbox.go` + Composer 三档（Enter / Ctrl+Enter / Ctrl+Shift+Enter） |
| 任务板 | 任务快照 + revision CAS + blockedBy + writeScopes 仅告警 | `board.go`：同语义，章节写作任务带 `section:<id>` 写作用域，失败自动重试 2 次 |
| 子智能体隔离 | 父级只收完成通知（最终文本 + 可选结构化 JSON） | `handoff.go`：章节产物 → `SectionHandoff{摘要/引用/论点/待办}`，全文留黑板 |

### 比「DSH + 多智能体 + 写作 skill」多出来的部分

1. **记忆**：DSH 没有记忆子系统（只有会话日志 + `AGENTS.md` + skills）。这里有四层——用户级长期规则（冲突消解）、项目级 `memory/project.md`（人工可读）、章节级 handoff、情景记忆（决策+反馈），并带相似合并与总量封顶。
2. **检索**：DSH 只有 ripgrep/glob/web（本机 session 全文检索还被禁用），没有向量 RAG。这里有 BM25+Dense+RRF 混合检索，外加三个领域检索单元：`search_claims`（论点图）、`search_past_decisions`（历史决策）、`search_memory`（三层记忆）。
3. **token 估算**：DSH 用 4 字符/token，中文与 JSON 严重低估。这里用 CJK 感知估算并取「词法 vs 字符」较大值——长 JSON/base64 不再被算成 1 个 token。
4. **确定性核验**：引用落地率、幽灵引用、数值保真审计、章节级 Diff 审批——这些 DSH 只能靠 skill 提示词"尽量别编"，这里是程序化判定并落盘。
5. **交付物**：LaTeX/DOCX/BibTeX/图表导出 + 一致性检查。

### 关键参数

```text
窗口 W            = inputs.json.context_window 或 131072
输出预留 O        = max_output_tokens 或 8192
余量 B            = min(65536, W×7%)
压缩阈值 threshold = floor(min(W×ratio, W−O−B))，ratio: drafting 0.75 / revision 0.70 / polish 0.72 / chat 0.80
保留尾部 retain   = floor((W−O)×0.16)
裁剪阈值          = 8192 字符 → head 4096 + tail 1024
任务重试          = attempts ≥ 2 置 failed
子智能体并发      = 3（写作）/ 1（审稿面板内部再并行 3 人）
```

### 新增事件与字段

- SSE：`inbox_update`、`board_update`、`handoff_update`
- 黑板：`board[]`、`inbox[]`、`handoffs{}`、`prompt_commit`、`prompt_log`
- 指标：`threshold_tokens / retain_tokens / pressure_pct / pruned_tool_results / prompt_rebuilds / prompt_delta_sections / handoff_count`
- `POST /api/v3/chat` 新增 `mode` 参数（`steer|queue|interrupt`），运行中自动入队而不是抢跑

设计文档：`docs/superpowers/specs/2026-12-16-thesisloom-paperharness-design.md`。

---

## v3.3：文档树写作 + 附件库 + 规范与超参数

这一版把「写作」从「一节一个固定提示词」换成现代 agent 的做法，并补齐了输入侧与配置侧。

### 1. 附件库：把参考文件变成「可调度的上下文单元」

![附件库](docs/images/v33/attachments-library.png)

- 支持拖入对话输入框、拖入附件库、点选文件或直接粘贴文本；解析 PDF / Word / PPT / Excel / Markdown / LaTeX / 纯文本（单文件 ≤25 MB，相同内容自动去重）。
- 上传后由**执行模型**自动生成「定位描述」：`summary`（这份文件是什么）、`key_facts`（关键事实）、`use_for`（该用在哪些章节/任务）、`locators`（可引用的原文定位点）、`tags`；分析失败会降级为启发式，不阻塞上传。
- 写作任务可以**显式勾选附件**（`attachment_ids`）：只有被选中的附件正文才会进入该任务的上下文，子智能体因此能自己判断「这次要不要传这份附件」。
- 附件库是独立全屏页：列表 + 展开详情（定位描述可手工修订、标签增删、正文预览、重新分析、删除）。

### 2. 论文画布：自由标题 + 折叠 + 逐块编辑

![文档树](docs/images/v33/canvas-document-tree.png)

- 不再把「一个章节」当成一个固定槽位：正文里的 `#/##/###` 会被自动识别成文档树（左目录可折叠），标题可重命名、可增删、可拖结构。
- 右侧是**逐块编辑**：标题块只承载标题，段落是独立块，可直接改写或让写作 agent 落笔；顶部有「全部展开 / 全部折叠 / 整篇预览 / 识别标题 / ＋章节 / 生成未完成部分」。
- 不再是「一章一个提示词」：点「生成未完成部分」后，写作 agent 会 **规划写作块 → 按需检索证据 / 读附件 / 读相邻章节 → 逐块写 → 确定性校验（数字是否来自原始素材、引用是否真实存在）→ 带问题清单修订一次 → 回写文档树 + 生成交接 + 引用核验**。每一步都通过 SSE 推进到计划面板，可中断、可按预算收口。

### 3. 设置页：上下文默认 1M，超参数可调

![设置](docs/images/v33/settings-hyperparameters.png)

- 上下文窗口默认 **1,000,000 tokens**（128K/256K/512K/1M/2M 一键切换），压缩水位默认 75%，压缩后保留最近 6 条消息；状态栏实时显示 `已用 / 窗口×水位`。
- 超参数分组：模型与接入 / 上下文预算 / 可靠性与重试（模型重试、工具重试、模型超时、工具超时）/ 预算与并发（最大步数、单轮 token、单轮成本、并发）/ 采样温度 / 附件与规范注入预算 / 字体缩放与主题。
- 保存立即生效（写 `<workspace>/settings.json`，0600 原子写），`恢复默认` 一键回滚。

### 4. 写作规范大页面 + 套路永久记忆

![写作规范](docs/images/v33/standards-page.png)

- 侧边栏「写作规范」进入全屏页：**规范库 / 长期记忆 / 导入** 三个 tab。
- 规范库内置 **王教授论文修改审稿框架**（Professor Wang revision advisor，13 个强制审稿 pass + P0–P4 优先级 + 意见输出格式），随仓库 `skills/professor-wang-revision/SKILL.md` 与 `internal/standards/assets/` 双份保存。
- 支持从文件或 URL 导入写作套路；启用后会注入写作 agent 的 system prompt（`## Enabled writing standards and routines (MUST follow)`）与审稿流程。
- 用户说「记住…」时写入长期记忆并参与相似合并；设置里可开关「自动记住」。

### 5. 其它

- 双模型分工、多套 API 配置、单文件 exe 与 v3.2 一致；新设置项与附件/规范注入预算都在设置页统一管理。
- 引用落地率、幽灵引用、数值一致性审计、Diff 审批、导出（Markdown/LaTeX/DOCX/BibTeX）保持可用。

---

## 真实用例走查：从一份实验素材到成稿（端到端）

> 下面所有截图都来自**实际运行**（真实模型 DeepSeek-V4.1-Flash，未使用任何构造数据）。课题：**面向标签稀缺场景的半监督图神经网络工业物联网故障诊断**。输入只有一段实验素材，没有提纲、没有文献、没有初稿。

### 步骤 0 · 空工作区

![空工作区](docs/images/walkthrough/00-empty-workspace.png)

左侧只有项目列表；中栏给出 3 条可点示例任务；右栏计划/上下文为空——不是一屏「功能按钮」，而是等你下指令。

### 步骤 1 · 录入实验素材（事实真源）

![素材弹窗](docs/images/walkthrough/01-materials-modal.png)

左栏「原始素材」→ 打开编辑器，粘贴实验数据、基线、消融、**尚未做的实验**以及写作要求。保存后系统立刻做一次数值一致性审计。这一步决定了后面所有数字的唯一来源。

### 步骤 2 · 文献调研 + 七章架构

> 用户：「先读我给的素材。请做一次深度文献调研（arXiv + OpenAlex），然后给出中文学位论文的七章架构，架构里要写明每章的写作要点。」

![调研进行中](docs/images/walkthrough/03-research-running.png)

运行中的中间过程全部可见：思考折叠、工具卡片（`run_deep_research` / `update_outline`）、计划推进、子智能体状态。

![调研与架构完成](docs/images/walkthrough/04-research-outline.png)

**耗时 247 秒、10 次工具调用**，产出 **43 篇结构化 PaperCard** 和一份中文学位论文七章架构（章节标题也由模型改写成中文）。这一轮里规划模型只做决策，长文生成留给执行模型。

### 步骤 3 · 并行撰写两章（任务板驱动）

> 用户：「按架构并行撰写「2. 相关工作」和「3. 方法」两章。数字严格按素材，缺失的地方标【待补充】。」

![任务板运行中](docs/images/walkthrough/05-drafting-board.png)

右栏「任务」页是并行写作的唯一真相：每章一个任务，带 owner、revision、`write_scope=section:xxx`、依赖关系；两个 writer 不会同时写同一节。

![任务板完成](docs/images/walkthrough/06-board-done.png)

**耗时 238 秒、14 次工具调用**：相关工作 3,782 字、方法 8,692 字，同时生成 2 份结构化交接（摘要 + 引用 + 待办），并完成数值一致性审计。

### 步骤 4 · 上下文压力与交接

![上下文面板](docs/images/walkthrough/07-context-pressure.png)

上下文页显示真实压力：`20.8k / 98.3k`（21.1%），提示重建仅 1 次、本轮增量 4 段（其余 7 段没有重发）；每章的交接只保留摘要、引用数、待办数——Lead 不会把全文塞回上下文。

### 步骤 5 · 3 视角盲审

> 用户：「运行一次 3 视角审稿，给出 Meta Summary 和最需要改的三点。」

![审稿](docs/images/walkthrough/08-review.png)

**耗时 209 秒、7 次工具调用**：3 位审稿人（写作编辑 / 数据保真 / 文献）并行评审，产出 Meta Summary、逐条意见与 Rebuttal 草稿；每条意见都能一键生成修改补丁。

### 步骤 6 · 局部改稿：可审阅的 Diff

在画布中**选中要改的片段**，输入要求，Copilot 只返回这一段的替换文本，生成 Diff 供你 Accept / Reject。

![Diff 待审](docs/images/walkthrough/09-patch-diff.png)

![Diff 已采纳](docs/images/walkthrough/10-patch-accepted.png)

采纳后章节从 8,656 字变成 8,692 字（只替换了选中的 113 字片段），并自动写入情景记忆（`patch_accepted`），下次改稿会先检索这条决策。

### 步骤 7 · 引用核验

![引用核验](docs/images/walkthrough/11-citations.png)

点「重新核验」对全文做确定性检查：相关工作 **26/26 条引用可溯源（100%）**，方法 **28/29（96.5%，1 条幽灵引用 `doc_id`）**。幽灵引用不是"提示词约束"，而是程序化比对文献池后的判定。

### 步骤 8 · 导出与过程留痕

![导出](docs/images/walkthrough/12-export.png)

Word（16.7 KB）、LaTeX（32.3 KB）、BibTeX、Markdown、Rebuttal 一键导出；图表与数值审计在同一页。

![记忆](docs/images/walkthrough/13-memory.png)

四层记忆：用户级规则、项目级 `memory/project.md`、章节交接、情景记忆（采纳/拒绝/审稿轮次）。

![轨迹](docs/images/walkthrough/14-trace.png)

每轮一个 `trace_id`，span 瀑布流覆盖 LLM / 工具 / RAG / 智能体 / 校验 / 护栏，成本与 token 归因到每一步。

### 这一轮到底发生了什么

| 指标 | 实测值 |
| :--- | :--- |
| 对话轮次 / 工具调用 | 4 轮 / 39 次 |
| 累计 tokens | 207,411 |
| 文献卡 | 43 篇（arXiv + OpenAlex + 滚雪球） |
| 成稿 | 相关工作 3,782 字 + 方法 8,692 字 |
| 任务板 | 6 个任务全部 done（含补丁任务） |
| 审稿 | 1 轮 3 视角，7 次工具调用 |
| 引用核验 | 26/26（100%）、28/29（96.5%） |
| 上下文 | 20.8k / 98.3k（21.1%），提示重建 1 次、增量 4 段 |
| 导出 | docx 16.7 KB、tex 32.3 KB |
| 人工介入 | 1 次 Diff 采纳、1 次素材录入 |

### 走查中发现并修掉的问题（真实记录）

1. **整节补丁会丢正文**：未选片段时，模型只回了摘要却替换了整节（8,656 → 479 字）。已修：整节改写走写作级提示并要求返回完整正文；同时加双向护栏（新内容 < 原文 50% 或片段补丁返回整节 → 拒绝并提示）。
2. **推理模型把思维链写进正文**：某次方法章正文混入英文思维链。已修：流式响应里区分 `reasoning` 与 `content`，并加 `StripMetaPreamble` 保守清洗 + 提示词禁止输出推理。
3. **同一章被连续读 8 次直到 token 预算熔断**：已修：加入 DSH 同款分级重复提醒（同工具连续 3/6 次注入提醒），并把 `read_draft_section` 默认返回限制在 2,500 字。
4. **中文断言 + 英文摘要被误判为"不忠实引用"**：跨语言无法用词面重合度判断，已修：跨语言只做「doc 是否存在 + 数字是否出现」的确定性检查，落地率从 0% 恢复为真实值。

### 复现

```powershell
.\ThesisLoom.exe                  # 双击或命令行启动
# 左栏「原始素材」粘贴素材 → 依次发送上面四条指令
# 画布选中片段 → 局部改稿 → Accept；导出页下载 docx/tex
```
