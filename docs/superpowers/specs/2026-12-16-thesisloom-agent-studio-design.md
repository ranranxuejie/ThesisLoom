# ThesisLoom Agent Studio 重构设计（v3.1）

> 状态：已确认（2026-12-16）｜ 范围：`desktop_ui/src/studio` + `internal/swarm` + `internal/api/v3_handlers.go`
> 配色更新（2026-12-20）：旧 `styles.css` / `theme-monochrome.css` 已删除，颜色统一由 [`docs/color-system.md`](../../color-system.md) 与 `desktop_ui/src/tokens.css` 管理；本文中关于「仅 run/ok/warn/err 状态色」的旧视觉描述以新规范为准。
> 参考：Codex Desktop、Google Antigravity、DeepSeek Harness、Cursor 3、Claude Desktop、OpenHands、Warp 的公开界面说明；Anthropic《Building effective agents》《Effective context engineering》《Multi-agent research system》；Claude API compaction / memory tool / citations 文档。

## 1. 问题定义

当前 v3 Studio 是「左中右三块卡片墙」：左栏是 Swarm/文献/原始数据三个 tab，中栏是论文画布，右栏是聊天。问题不是配色，而是**过程数据没有生产端**：

- `Blackboard.Plan`、`Subagents`、`ChatMessage.ToolCalls`、`ContextState`、`EpisodicMemory`、`HarnessStats` 六个字段已定义但从未写入，右栏没有可渲染的数据。
- v2 已实现的 `agent/harness`、`rag`、`ctxeng`、`observability` 四个包，v3 链路一个都没接。
- 对话流里工具调用只有 `<details>` 里一行文本，没有耗时、重试、状态、产物。

因此本次改造 = **补数据生产端 + 按主流 agent 产品重排信息架构**。

## 2. 目标与非目标

### 目标
1. 三栏布局：左侧项目列表、中央对话流（含工具调用/思考/ Diff 中间过程）、右侧 Run Console（计划/子智能体/上下文/记忆/轨迹），底部状态栏。
2. 六项能力落地：重试（含轮级 regenerate）、检索、上下文管理、长短期记忆、定期压缩、防失控熔断；并补可观测与 HITL 可视化。
3. 所有过程数据落盘可恢复、可通过 SSE 实时推送、可通过 API 单独查询。

### 非目标
- 不改 `internal/workflow`（v2 确定性状态机）与 `internal/api/snapshot.go` 的既有语义。
- 不重写 `desktop_ui/src/styles.css`（遗留样式），新样式全部在 `studio/*.css`。
- 不做安装包打包（msi/exe）验证。

## 3. 布局规格

```
┌ TopBar 48px ────────────────────────────────────────────────────────────────┐
│ logo · ThesisLoom / <project> ▸ <mode>   │ ⌘K │ model ▾ │ theme │ win ctrls  │
├ Rail 52 ┬ LeftSidebar 264 ┬ Main (flex) ──────────────────┬ RunConsole 344 ┤
│ 对话    │ ⌕ 搜索项目 [+新建]│ ViewTabs: 对话|画布|证据|审稿|导出 │ 计划|智能体  │
│ 画布    │ ● project rows   │ MessageList                      │ 上下文|记忆  │
│ 文献    │ ── 本会话资产 ── │  ToolCallCard / ThinkingBlock    │ 轨迹         │
│ 记忆    │ 对话 12 轮…      │  DiffCard(accept/reject)         │              │
│ 设置    │ 画布 7 章…       │ Composer [＋][/命令] [模型] [发送]│              │
├─────────┴──────────────────┴──────────────────────────────────┴──────────────┤
│ StatusBar 26px: ●运行中 · stage · 24.1k/40k tok · $0.04 · 工具8 · 重试1 · SSE │
└─────────────────────────────────────────────────────────────────────────────┘
```

- 断点：≤1440 右栏 320px；≤1180 右栏转覆盖抽屉（Esc 关闭）；≤900 左栏转抽屉。
- 工具调用默认**单行折叠**：状态图标 + 工具名 + 参数摘要 + 耗时 + 重试徽章；展开显示参数 JSON、结果预览、产物句柄、错误。
- 思考默认折叠为「思考了 N 秒」，展开显示全文。
- 空状态：3 条示例任务 + 最近项目。
- 视觉：沿用 monochrome 令牌，仅状态语义色（run/ok/warn/err），其余保持黑白灰。

## 4. 数据契约

### 4.1 Go 类型（`internal/swarm/types.go`）

```go
type ToolCallRecord struct {
    ID, Tool, ArgsPreview, Status, OutputPreview, ArtifactRef, Error string
    DurationMS int64; Retries int; StartedAt, EndedAt string
} // Status: running|done|failed|retried|intercepted|cancelled

type PlanStep struct {
    ID, Title, Stage, Status, Owner, Detail, UpdatedAt, Kind string
    Index int
} // Status: pending|running|done|failed|skipped

type SubagentState struct {
    ID, Name, Role, Status, CurrentTool, Summary, StartedAt, EndedAt string
    Retries int; DurationMS int64; StepCount int
}

type ContextMetrics struct {
    EstimatedTokens, BudgetTokens int; UtilizationPct float64
    CompactionCount, SavedTokens, PinnedTokens int
    LastCompactedAt, CompactedSummary string
    OffloadedArtifacts, IndexedChunks, MemoryRules, RetrievedChunks int
}

type HarnessStats struct {
    TotalRetries, LoopInterceptions, CircuitTrips, TotalToolCalls int
    StepsTaken, TokensUsed int; CostUSD float64
}

type EpisodicEntry struct {
    ID, Kind, Summary, Feedback, Timestamp, SectionID string; Score float64
}

type CitationReport struct {
    SectionID string; TotalCitations, ValidCitations int
    GhostCitations []string; UnfaithfulClaims []string
    GroundingRate, HallucinationRate float64; Passed bool; CheckedAt string
}
```

`Blackboard` 新增：`CitationReports []CitationReport`、`TraceID string`、`ContextState`（扩展字段）、`HarnessStats`（扩展字段）。

### 4.2 SSE 事件（新增）

| 事件 | data |
|---|---|
| `turn_started` | `{message_id, trace_id}` |
| `thinking` | `{delta}` |
| `plan_update` | `{plan: PlanStep[]}` |
| `subagent_update` | `{subagent: SubagentState}` |
| `tool_call_started` | `{call_id, tool, args_preview, agent}` |
| `tool_call_finished` | `{call_id, tool, status, duration_ms, retries, output_preview, artifact_ref, error}` |
| `retry` | `{scope, attempt, delay_ms, error, tool}` |
| `compaction` | `{before_tokens, after_tokens, saved_tokens, backfilled[], summary}` |
| `retrieval` | `{query, count, hits:[{doc_id,title,score,preview}]}` |
| `context_update` | `{context: ContextMetrics, harness: HarnessStats}` |
| `memory_updated` | `{rules, episodic}` |
| `turn_done` | `{message_id, tokens, cost_usd, duration_ms}` |

### 4.3 API

| 方法 | 路径 | 说明 |
|---|---|---|
| GET | `/api/v3/workspace` | 已有；`blackboard` 现包含 plan/subagents/context_state/harness_stats/episodic_memory/citation_reports |
| POST | `/api/v3/chat` | 已有 |
| POST | `/api/v3/chat/retry` | **新增**：删除最后一条 assistant 消息，复用其 user 输入重跑一轮 |
| GET | `/api/v3/memory` | **新增**：长期记忆规则 + 情景记忆 |
| POST | `/api/v3/memory/rule` | **新增**：写入确认规则（冲突消解） |
| POST | `/api/v3/memory/delete` | **新增**：删除规则 |
| GET | `/api/v3/context` | **新增**：上下文指标 + 约束台账 + 外置句柄 |
| GET | `/api/v3/traces` | **新增**：按 trace_id 取 span 瀑布流 |

## 5. 算法与参数

| 机制 | 参数 | 位置 |
|---|---|---|
| LLM 重试 | max_retries=2，退避 500ms×2^n + jitter(±25%)，上限 6s，可重试 429/5xx/超时/EOF | `internal/llm`（复用，补 jitter + OnRetry） |
| 工具重试 | 仅只读幂等工具，max 2 次，退避 400ms×2^n；写工具不重试 | `internal/swarm/retry.go` |
| 防失控 | 指纹去重、A→B→A 振荡、单工具连败 3 次熔断、全局连败 4 步中断、步数 8/时长 180s/token 80k/$2 | 复用 `internal/agent.AgentHarness` |
| 上下文预算 | 总预算 24k（可配），pinned 10%、证据 40%、近期 30%、输出 15%、余量 5% | `internal/swarm/context.go` |
| 压缩 | 水位 65% 触发；保留最近 4 条；pinned 台账永不压缩；压缩后实体回填校验；连续失败 3 次本会话禁用 | 复用 `ctxeng.ContextCompactor` |
| 外置 | 已定稿章节 >1200 字外置为 artifact，注入 200 字摘要 + 关键符号 + `read_draft_section` 句柄 | 复用 `ctxeng.ArtifactOffloader` |
| 检索 | BM25+Dense 各取 top-30，RRF(k=60) 融合，可选 rerank；父子分块；元数据过滤 | 复用 `rag.HybridRetriever` |
| 引用核验 | 正则抽 `[cite:x]`，核对真实文献池，句级忠实度，幽灵引用记入 `CitationReports` | 复用 `rag.CitationVerifier` |
| 长期记忆 | 仅接受 confirmed 规则；Jaccard 0.55 冲突覆盖；拒绝猜测词；上限 12 条注入 | 复用 `ctxeng.LongTermMemoryStore` |
| 情景记忆 | patch_accepted/patch_rejected/review_round/milestone；按 token 相似度召回 top-3 注入 | `internal/swarm/memory.go` |

## 6. 组件树（前端）

```
StudioApp
├ AppShell
│ ├ TopBar
│ ├ LeftSidebar (Rail + ProjectList + SessionAssets)
│ ├ MainArea
│ │ ├ ViewTabs
│ │ └ ChatCenter (MessageList → MessageBubble → ThinkingBlock/ToolCallCard/DiffCard) + Composer
│ ├ RunConsole (PlanPanel | SubagentPanel | ContextPanel | MemoryPanel | TracePanel)
│ ├ StatusBar
│ ├ CommandPalette (⌘K)
│ └ Modals (SettingsModal, WritingProfileModal)
├ CanvasView / EvidenceView / ReviewView / PublishView（复用）
```

状态管理：`useStudioStore`（单 store，SSE reducer 合并 workspace 与流式增量；`refresh` 兜底全量拉取）。

## 7. 验证

1. `go build ./...`、`go vet ./...`、`go test ./...`。
2. `npm run build`（tsc + vite）零错误。
3. `go run ./cmd/thesisloom --no-ui --port 18765` + `npm run dev -- --port 1510`，用 Playwright/截图逐项核对：三栏比例、工具卡折叠展开、Diff 决策、右栏五面板、状态栏、空状态、窄屏抽屉。
4. 用 `?preview=1` 的固定 fixture 点亮全部面板（无需真实模型 key），保证视觉验收可复现。
5. 单测覆盖：压缩触发与回填、工具重试与熔断、长期记忆冲突消解、轮级 retry、计划/子智能体状态机。

## 8. 风险

- 无可用模型 key 时无法跑真实端到端，只能 fixture + 单测验证；有 key 时补一次真跑。
- `rag.GetProjectRetriever` 首次索引有 IO 开销，用进程内缓存 + 项目 mtime 失效。
- 右栏数据依赖 SSE 顺序，store 需要幂等合并（按 id upsert）。
