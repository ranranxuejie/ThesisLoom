# ThesisLoom PaperHarness 设计（v3.2）

> 目标：在**覆盖 DeepSeek Harness（DSH）全部关键 harness 能力**的前提下，用论文写作的领域确定性形成 DSH + 多智能体 + 写作 skill 无法达到的效果。
> 依据：本机安装版 DSH（`app.asar`，`DSH_PROFILE=desktop`）源码与 README 实测；日期 2026-12-16。

## 1. DSH 的真实机制（带参数与出处）

| # | 机制 | 关键参数 / 语义 | 出处 |
|---|---|---|---|
| 1 | 分节系统提示 | 段按 `order` 排序：−1000 identity、0 persona、500 plan、600 team、900 file-ref、1000–1710 工具段、2000–3100 web/subagent/MCP、9000 deliverables、10200 persona suffix；同名段就近作用域覆盖；只追加**变化段**，未变指令留在历史；工具 `guidance` 随工具可见性出现/消失 | `dsh-system-prompt/src/index.ts:192` |
| 2 | 运行时上下文快照 | 独立 user 角色段：100 cwd、110 sandbox、115 approval、120 subagent、200 harness source、210 web、220 plugin clis；`suppressRuntimeContext()` 可临时隐藏 | 同上 |
| 3 | 压缩触发 | `floor(min(W×0.8, W−O−B))`；`B`=headroom 65,536；`retainRatio 0.16`；`compactionRetries 1`；按 model 精确覆盖 `modelPolicies` | `dsh-compaction-basic/src/config.ts:191` |
| 4 | 压缩顺序 | 压力超阈值 → 先跑**零成本裁剪** → 重测 → 仍超才调 LLM 摘要；system head 永不压缩，压缩后下一请求**重建头节点** | `dsh-compaction-basic/src/index.ts:346`、`region.ts:132` |
| 5 | 工具结果裁剪 | 文本 >8192 字符 → head 4096 + `[... tool result middle pruned ...]` + tail 1024（按码点） | `dsh-compaction-tool-result-pruner/src/config.ts:7` |
| 6 | 大输出落盘 | `maxInlineTokens 12500`；首尾各半；落盘 0700 私有目录、30 天清理；模型只见有界预览 + `Omitted N bytes. Full formatted result stored at: <path>` | `dsh-spill-policy/README.zh.md:43` |
| 7 | 收件箱 / 插话 | `agent/inbox/spliced`；轮次边界原子领取 queued + 一条提示；步骤间领取 next-step；working agent 收到的消息在**下一步**以 Steer 生效，不打断当前 step | `dsh-agent-loop/README.zh.md:48` |
| 8 | Agent Team | 任务快照 `{id, revision, subject≤200, description≤16k, status, owner, blockedBy[], writeScopes[]}`；就绪=pending 且 blockedBy 全 completed；变更必须带 `expectedRevision`，否则 `TEAM_TASK_STALE_REVISION`；writeScopes 只告警不阻断 | `dsh-agent-team/src/task-board.ts` |
| 9 | 子智能体 | fork 种子=父级截至最后 `turn/end` 的已完成轮次（进行中不可见）；spawn 全新上下文；**父级只收完成通知=最终文本+可选 `Structured result:<JSON>`**，子级 transcript 不出子会话 → 天然防上下文爆炸；`maxActiveSubagents 8`、`maxDepth 1`，超限直接拒绝不排队 | `dsh-subagent/README.zh.md` |
| 10 | Workflow | `agent/parallel/pipeline/phase/log`；`opts.schema` 校验返回对象；子 agent 失败→`null`；误用→致命 `WorkflowError`；`maxTotalAgents 1000`、父级结果 `maxResultChars 50000` | `dsh-workflow/README.zh.md` |
| 11 | 可靠性 | 重试在**步骤边界**（`agent/request-error`），`maxRetries 5`、`delay=min(init·2^(n−1)·(1−r+2r·rand), max)`、500→10000ms、jitter 0.1、尊重 `Retry-After`、**无模型 fallback**；检查点记录**执行意图**，崩溃后未知副作用写 `TOOL_OUTCOME_UNKNOWN` 且**不自动重放** | `dsh-llm/src/retry-policy.ts`、`dsh-session-checkpoint-policy` |
| 12 | 重复调用提醒 | 同工具同参数连续 3/5/8 次分级提醒（3 次短、5/8 次详细），注入为工具结果之后的合成 user 消息；记录类工具排除 | `dsh-repeat-tool-reminder` |
| 13 | 技能按需加载 | 首次 pre-step 注入 `<available_skills>`（仅 name + ≤500 字符描述）；正文按需 `skill(name)` | `dsh-skill-filesystem/README.zh.md:48` |
| 14 | 权限分档 | 预设=沙箱模式×审批策略：`read-only` / `workspace-write` / `danger-full-access` × `ask|never` | `dsh-permission-presets` |

**DSH 的空白（也是可超越点）**：无记忆子系统（只有 append-only 会话日志 + `AGENTS.md` ≤64 KiB/链 + skills）；无向量检索（只有 ripgrep/glob/web，且本机 session 全文搜索被禁用）；token 估算按 **4 字符/token**，CJK 严重低估；无引用/数值核验；无确定性流程与章节级 diff 审批；无论文交付物（LaTeX/DOCX/BibTeX）。

## 2. 设计原则

1. **harness 层照抄 DSH 的工程结论**（分节增量提示、压力式压缩、零成本裁剪先行、意图检查点、任务板 CAS、子智能体结构化回传、分级提醒），因为这些都是通用最优实践。
2. **领域层用确定性替代概率**：论文的红线（数字、引用、术语、大纲）不交给模型"记得住"，而是钉进不可压缩的台账 + 事后确定性核验。
3. **上下文按"论文对象"组织**，不按"聊天轮次"组织：章节、论点、证据、审稿意见是一等上下文单元。

## 3. 架构变更

```
internal/swarm/
├── prompt.go      [新] 分节提示注册表 + 增量提交 + 压缩后重建
├── context.go     [改] 压力策略(W/O/B/ratio/retain) + 零成本裁剪 + 检查点
├── inbox.go       [新] 收件箱：queue / steer / interrupt 三档语义
├── board.go       [新] 任务板：CAS 认领、依赖、写作用域、重试
├── handoff.go     [新] 结构化交接：章节产物 → 摘要 + 引用 + 待办
├── memory.go      [改] 分层记忆 + 合并（consolidate）
├── retrieval.go   [改] 论点检索 / 过往决策检索 / 记忆检索
├── lead.go        [改] 步骤边界领取 steer、任务板驱动、handoff 汇总
└── workers.go     [改] worker → 任务板任务，产物写 handoff 而非全文回传
```

### 3.1 分节提示（`prompt.go`）

段表（order 对齐 DSH 语义）：

| order | 段名 | 是否 pin | 内容 |
|---|---|---|---|
| −1000 | `identity` | ✅ | Lead Architect 身份与总目标 |
| 0 | `persona` | ✅ | 写作规范（语气/语言/venue） |
| 100 | `mode_policy` | ✅ | drafting / revision / polish 的阶段策略 |
| 200 | `fidelity` | ✅ | 原始实验素材 + "数字不可改"硬约束 |
| 300 | `ledger` | ✅ | ConstraintLedger 钉住块 |
| 400 | `manuscript` | ✅ | 章节状态 + 各节 handoff 摘要（**不塞全文**） |
| 500 | `memory` | ✅ | 长期记忆规则（≤12 条） |
| 600 | `episodic` | ❌ | 相似情景记忆（≤3 条） |
| 700 | `evidence` | ❌ | 本轮检索证据 |
| 800 | `tool_guidance` | ❌ | 仅渲染当前可见工具的指引 |
| 9000 | `contract` | ✅ | 输出契约（引用格式、禁编造、语言） |

- 每段有 digest；`PromptCommit{Digest, SectionDigests, Epoch}` 存黑板。
- 未压缩且 epoch 未变 → 只把**变化段**作为一条 `system` 增量消息追加（DSH 语义）。
- 压缩发生或 epoch 变 → 本轮发**完整重建**（等价 DSH 的 head 重建）。

### 3.2 压力式上下文（`context.go`）

```go
type ContextPolicy struct {
    WindowTokens, OutputReserve, HeadroomTokens int
    ThresholdRatio, RetainRatio float64
    CompactionRetries int
}
threshold = floor(min(W×ratio, W−O−B))
retain    = floor((W−O)×retainRatio)
```

- 默认 `W=131072`（可用 `inputs.json.context_window` 覆盖），`O=8192`，`B=min(65536, W×0.07)`，`ratio` 按模式 0.80/0.75/0.70，`retainRatio 0.16`，`retries 1`。
- **零成本裁剪先行**：工具结果 >8192 字符 → head 4096 + 标记 + tail 1024；裁剪后重估，未超阈值则**不调 LLM**。
- 仍超阈值 → 保留尾部逐字（≥retain）+ 生成单条 `<compacted-summary>` 检查点；失败重试 1 次，再失败回退确定性摘要（不阻塞本轮）。
- token 估算用 CJK 感知的 `rag.EstimateTokens`（对比 DSH 的 4 字符/token，中文场景误差从 2–4× 降到 ~10%）。

### 3.3 收件箱（`inbox.go`）

| 模式 | 语义 | 对应 DSH |
|---|---|---|
| `steer` | 运行中：在**下一个步骤边界**作为 user 消息注入，不打断当前工具 | Steer |
| `queue` | 运行中：本轮结束后作为下一轮输入 | Queue |
| `interrupt` | 立即取消当前 run，然后以该消息开新轮 | Send Now |

空闲时任何模式都直接开新轮。领取后状态 `claimed`，轮末 `done`。

### 3.4 任务板（`board.go`）

```go
type BoardTask struct {
    ID, Subject, Kind, SectionID, Status, Owner, Result string
    BlockedBy, WriteScope []string
    Revision, Attempts int
    CreatedAt, UpdatedAt string
}
```
- 就绪 = `pending` 且 blockers 全 `done`；`ClaimTask(id, expectedRevision, owner)` CAS；`CompleteTask(id, expectedRevision, result)`；`FailTask` 自增 attempts（≤2 重试）。
- 写作任务按章节建任务，`WriteScope=[section_id]` 只做告警不阻断（与 DSH 一致）。
- 任务板是右栏"任务"页的数据源，也是 Lead 判断进度的唯一真相。

### 3.5 结构化交接（`handoff.go`）

worker 完成后写 `SectionHandoff{SectionID, Title, Summary200, Citations[], Claims[], OpenQuestions[], CharCount, ArtifactRef}`；**Lead 上下文只拿 handoff 摘要**，全文留在黑板/artifact。等价 DSH "父级只收完成通知"，但摘要字段是论文语义的。

### 3.6 记忆（`memory.go`）

| 层 | 存储 | 写入规则 |
|---|---|---|
| 用户级 | 全局 LTM JSON（已有） | 仅确认规则；Jaccard 0.55 冲突覆盖；拒绝猜测词 |
| 项目级 | `projects/<slug>/memory/project.md` | 里程碑/架构决策/术语表，人工可读 |
| 章节级 | `SectionHandoff` | worker 自动写 |
| 情景级 | `Blackboard.EpisodicMemory` | 补丁采纳/拒绝、审稿轮次 |

**合并（consolidate）**：条目 >40 时按相似度合并、按 90 天未命中淘汰、每类封顶；合并事件写入轨迹。

### 3.7 检索（`retrieval.go`）

在已有 hybrid RAG 上增加三个**领域检索单元**（DSH 完全没有）：
- `search_claims(query)`：按论点/证据图检索（不是按文本块）。
- `search_past_decisions(query)`：检索情景记忆 + 历史对话 + 任务板结果。
- `search_memory(query)`：检索三层记忆（source_type=memory，带先验加权）。
- 检索路由：新任务/改稿前**预取**；对话中**按需**。

## 4. 与 DSH 的能力对照

| 能力 | DSH | ThesisLoom v3.2 |
|---|---|---|
| 分节增量提示 | ✅ | ✅ 对齐（含 pin 与重建） |
| 压力式压缩 + 零成本裁剪 | ✅ 0.8/0.16/8192/4096/1024 | ✅ 同参数，CJK 感知估算 |
| 大输出落盘 | ✅ 12.5k tokens | ✅ 章节 artifact + 句柄 |
| 收件箱三档插话 | ✅ | ✅ queue/steer/interrupt |
| 任务板 CAS + 依赖 + 写作用域 | ✅ | ✅ 论文任务语义 |
| 子智能体上下文隔离 | ✅ 完成通知 | ✅ handoff 摘要（论文语义） |
| 结构化结果校验 | ✅ workflow schema | ✅ handoff 字段级校验 |
| 重试/超时/重复提醒 | ✅ | ✅ + 硬拦截分级 |
| 记忆 | ❌（AGENTS.md + skills） | ✅ 四层 + 合并 + 冲突消解 |
| 向量/混合检索 | ❌ | ✅ BM25+Dense+RRF |
| 引用落地核验 | ❌ | ✅ 幽灵引用/不忠实断言 |
| 数值保真审计 | ❌ | ✅ 原始素材逐字比对 |
| 章节级 Diff 审批 | ❌ | ✅ Accept/Reject + 情景记忆 |
| 确定性流程 + 断点 | 部分（checkpoint） | ✅ 阶段状态机 + 章节级 |
| 交付物 | ❌ | ✅ LaTeX/DOCX/BibTeX/图表 |

## 5. 验证

1. 单测：提示增量/重建、压力阈值公式、裁剪不触发摘要、收件箱三档领取、任务板 CAS/依赖/重试、handoff 字段校验、记忆合并。
2. 真机 e2e：一轮含 `steer` 插话 + 任务板驱动的并行写作 + handoff 汇总；断言上下文 token 相比 v3.1 下降、任务板状态正确。
3. 对比 eval（`internal/eval` 扩展）：同一课题下 "通用 agent 路径" vs "PaperHarness 路径"，比较引用落地率、数值保真率、输入 token。

### 实测结果（2026-12-16，真实模型 DeepSeek-V4.1-Flash）

| 观测项 | 第 1 轮（首次，需重建） | 第 2 轮（增量） |
|---|---|---|
| `prompt_rebuilds` | 1 | **1（未增加）** |
| `prompt_delta_sections` | 2（episodic/evidence） | **5（ledger/manuscript/memory/episodic/evidence），其余 6 段未重发** |
| `estimated_tokens` | 12,358 | 13,246（+888） |
| `threshold_tokens` / `pressure_pct` | 98,304 / 12.6% | 98,304 / 13.5% |
| `handoff_count` | 0（本轮开始时尚未生成） | 2（experiments 1292 字 / conclusion 454 字） |
| 任务板 | — | 3 个任务 done，`write_scope=section:conclusion`，revision 2 |
| 收件箱 | steer 入队 → 下一步生效 → done | — |

结论：第二轮**只发送 5/11 个变化段**，系统头未重建，上下文总量仅增长 888 tokens；同时任务板、交接、插话全部按语义落库。

## 6. 风险

- 分节增量的 digest 若与压缩 epoch 不同步，会漏发更新 → 用 epoch+digest 双校验，异常时退回全量重建。
- 任务板 CAS 与 worker goroutine 并发 → 所有变更走项目锁 + revision 校验。
- 收件箱与 `registerRun` 的取消语义交互 → interrupt 先 cancel 再入队，steer/queue 不触发 cancel。
