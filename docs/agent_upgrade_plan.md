# ThesisLoom Agent 架构升级与面试包装规划（v2.0）

> 适用仓库：`D:\2026\ThesisLoom` ｜ 目标岗位：大模型 Agent / RAG / AI 应用开发实习生  
> 核心定位：将现有的“确定性长文档 Workflow”升级为 **“Workflow 主干 + 自主 ReAct Agent 子循环 + Hybrid RAG 防幻觉 + Harness 约束底座 + Context Engineering + Trace/Eval 闭环”** 的生产级 Multi-Agent 协作引擎。

---

## 零、项目现状诊断与目标定位

### 1. 当前已有硬核工程资产（面试可直接复述，切忌推翻重写）

- **手写状态机与断点续跑（`workflow.py` / `core/state.py`）**：`pre_research -> drafting -> review_pending -> reviewing -> done` 五阶段流转；细粒度节点级 Checkpoint 与版本化 `snapshots/` 回滚机制。
- **HITL（Human-in-the-Loop）人工审批卡点**：通过 `workflow_actions.json` 实现 `set_architecture_force_continue`、`enter_reviewing`、`confirm_next_review_round` 等挂起确认。
- **基础防失控护栏**：审稿循环强制 `MAX_REVIEW_ROUNDS_SAFETY_LIMIT = 20` 上限，无改写子节时提前退出防空转。
- **多模型接入与 JSON 容错（`core/llm.py` / `core/nodes.py`）**：兼容 OpenAI / Anthropic / OpenRouter / 火山引擎；内置 Token 估算与成本记录、SSE 泄漏清洗、`_call_llm_safe` 重试及 `_extract_json_payload` 结构化兜底。
- **多源学术检索与完整桌面端（`backend_api.py` / `desktop_ui/`）**：已对接 Semantic Scholar / OpenAlex / CORE 三路搜索，前后端分离可本地运行演示。

### 2. 对标大厂 Agent 岗的 4 个核心短板

1. **缺少原生 Function Calling / Tool Use 与自主 Agent Loop**：`core/llm.py` 目前仅做单轮文本调用（无 `tools` / `tool_calls` 协议），检索写在 `node_search_paper` 固定流程中，模型无法根据信息缺口自主选工具、多轮补查或反思收敛。
2. **缺少 Hybrid RAG 与确定性防幻觉核验**：面对本地异构资料（笔记、PDF、已检索论文），缺乏 Chunk 切分 + BM25/向量混合检索 + 引用溯源闭环，无法防止长文生成“幽灵引用”或事实篡改。
3. **缺少显式 Context Engineering 与中途改需求重规划**：长篇分节写作中容易发生术语/论点漂移（Context Drift），缺少结构化硬约束台账、外置大对象按需读取以及“运行中改需求”的安全中断合并能力。
4. **缺少标准化 Trace/Span 观测与离线 Eval 量化指标**：现有 `workflow_events.jsonl` 与 `workflow_metrics.json` 偏粗粒度日志，缺少树状 `trace_id / span_id` 耗时费用分析与“改造前 vs 改造后”的消融评测数据。

---

## 一、目标架构与目录演进规划

**架构原则（面试黄金法则）**：外层保留 `workflow.py` 确定性主干锁死合规与阶段卡点；将高不确定性的“调研、核查、精准改稿”下沉为受 `Agent Harness` 约束的局部 ReAct/Plan-and-Execute 子循环。

```text
D:\2026\ThesisLoom
├── core/
│   ├── llm.py                 # [改造] 扩展 OpenAI/Anthropic 原生 tools & tool_calls 协议
│   ├── state.py               # [改造] 增加 ConstraintLedger、trace_id 与重规划状态字段
│   ├── nodes.py               # [改造] pre_research 与 reviewing 接入 Agent 子循环
│   ├── tools/                 # [新增] Tool Registry、Schema 校验、超时重试、幂等与并发汇聚
│   ├── agent/                 # [新增] loop.py (Orchestrator) + harness.py (熔断/拦截/校验)
│   ├── rag/                   # [新增] 分块器、BM25+向量混合检索、RRF、Citation Verifier
│   ├── context/               # [新增] ConstraintLedger、65% 水位压缩防丢、大产物外置句柄
│   └── observability/         # [新增] Trace/Span 采集器与成本归因聚合
├── mcp_server/                # [新增] 标准 MCP Server 暴露学术检索与本地资料工具
├── eval/                      # [新增] Benchmark 课题集与 Baseline vs V2 自动化消融评测脚本
├── desktop_ui/ & backend_api.py # [增量] 新增 Trace/Cost/引用核验可视化面板
└── docs/agent_upgrade_plan.md # 本升级规划文档
```

---

## 二、五阶段详尽改造清单

### Phase 1：Tool Use 底座 + Tool Registry + MCP Server（对应 Day 4 / Day 5）

**目标**：打通模型原生 Function Calling 链路，把零散检索与本地读写沉淀为企业级工具层。

1. **升级 `core/llm.py` 双协议 Tool Calling**：
   - `call_llm` 支持可选 `tools`、`tool_choice` 与 `messages` 历史列表输入；统一返回结构化对象 `{content, tool_calls, usage, finish_reason}`，兼容 OpenAI `tool_calls` 与 Anthropic `tool_use` 块，并保持现有纯文本调用向后兼容。
2. **建设 `core/tools/` 工具注册与可靠性执行层**：
   - `registry.py`：统一注册工具元信息（`name`、`description`、JSON Schema、权限等级 `read_only` / `write`、单次超时、是否幂等）。
   - `executor.py`：实现参数 JSON Schema 预校验（失败回传结构化修正提示给 LLM）、仅对 `read_only`/幂等工具做指数退避重试、基于 `asyncio` / 线程池对无依赖工具做并发度受控执行（`max_concurrency=4`）与部分失败聚合（Partial Failure Handling）、以及超长出参入上下文前截断清洗。
   - **首批注册工具**：`search_openalex`、`search_semantic_scholar`、`search_core`、`read_local_note`、`query_knowledge_base`、`verify_citation`、`read_draft_section`、`patch_draft_section`。
3. **新增 `mcp_server/` 标准协议适配**：
   - 将学术检索与本地项目知识库封装为标准 MCP Server（支持 stdio/SSE），实现一套工具能力同时服务 ThesisLoom 内部 Agent 与外部客户端（如 Claude Code / Cursor / Antigravity），并支持按阶段动态加载工具子集（Tool RAG / 按 Stage 过滤，控制 Prompt 长度）。

---

### Phase 2：混合式 Agent Loop + 独立 Harness 护栏（对应 Day 8）

**目标**：实现 `Orchestrator` 与 `Agent Harness` 的工程解耦，赋予系统真正的自主循环与防失控能力。

1. **构建 `core/agent/harness.py`（确定性约束与校验底座）**：
   - **三重硬预算**：单次 Agent 子循环强制限制 `max_steps`、`max_wall_time`、`max_tokens / max_cost_usd`。
   - **重复与振荡检测**：计算每次调用指纹 `(tool_name, canonical_args_hash)`，同一指纹连续命中 ≥ 2 次或出现 `A -> B -> A -> B` 乒乓振荡时拦截执行，向上下文注入强制纠偏提示要求换路径或收敛。
   - **两级熔断器（Circuit Breaker）**：单工具连续报错 3 次本轮禁用；全局连续异常 4 步直接中断 Loop 并触发**携带有效中间结果的优雅降级汇总**。
   - **权限与沙箱路径守卫**：写操作工具（如修改正文/覆写输入文件）强制限制在当前 `projects/<name>/` 沙箱目录内，高危操作触发既有 HITL 挂起审批。
2. **构建 `core/agent/loop.py`（Orchestrator 编排循环）**：
   - 实现标准 5 步 Loop：`Assemble Context -> LLM Decision -> Harness Guard & Dispatch -> Observe & Truncate -> Termination Check`（支持显式 `finish` 工具 + 确定性 Verifier 断言终止）。
3. **改造核心业务节点（`core/nodes.py`）**：
   - **`ResearchAgent`（升级 `pre_research`）**：由原来的“一次查完”改为 Agentic 多轮调研——先初查，再由 Agent 自主分析空白与不足并生成补充 Query（最多 3 轮），最终产出结构化文献综述矩阵与研究缺口。
   - **`ReviewVerifierAgent`（升级 `reviewing`）**：审稿不再只靠模型“盲审文本”，审稿 Agent 可主动调用 `verify_citation`、`query_knowledge_base`、`read_draft_section` 跨章节核查证据后，再生成带精确定位的改写指令。

---

### Phase 3：本地 Hybrid RAG + Citation Grounding 防幻觉闭环（对应 Day 6 / Day 7）

**目标**：彻底解决“有资料检索不到”和“正文编造假文献/假数据”两大痛点，形成可量化的防幻觉数据。

1. **文档解析与结构化切片（`core/rag/chunker.py`）**：
   - 针对用户放入 `inputs/` 的参考笔记、Markdown、PDF 摘要与已召回论文，落地**标题层级 + 父子文档切分（Parent-Child）**：子块（~200–300 Token）用于高精度向量与关键词检索，命中后按 `parent_id` 反查完整父块（~1000 Token）送入生成；每个 Chunk 强制绑定不可变元数据 `{doc_id, title, source_type, page_or_section, year}`。
2. **混合检索引擎（`core/rag/retriever.py`）**：
   - **BM25 倒排索引 + Embedding 稠密向量检索**双路并行（对人名、公式代号、模型名、年份等精确字段靠 BM25 兜底），采用 **RRF（倒数排名融合）** 合并排序，支持可选轻量 Rerank 精排与元数据 Pre-filtering。
3. **强制溯源与确定性 Citation Verifier（`core/rag/verifier.py`）**：
   - 修改 `core/prompts.py` 中 `node_writer` / `node_rewrite` 提示词：要求事实性陈述与数据必须显式标注 `[cite:doc_id]`。
   - 写作节点输出后经过 `Harness` 的 `CitationVerifier`：**正则抽取全部 `[cite:id]` → 核对 `id` 是否存在于真实召回池/文献库 → 对关键断言调用轻量忠实度（Faithfulness）校验**；若发现幽灵引用或无依据断言，自动打回局部重写（最多 2 轮）。

---

### Phase 4：显式上下文工程 + 长期记忆 + 中途改需求重规划（对应 Day 9）

**目标**：压降长文档 Token 成本、消除前后章节漂移，并支持写作途中优雅变更需求。

1. **硬约束台账 `ConstraintLedger` 与压缩防丢闭环（`core/context/ledger.py`）**：
   - 将论文全局红线（核心论点、已定义术语/符号表、否定约束如“不要引入未验证实验数据”、结构化大纲、已完成章节摘要）抽离为独立 JSON 台账，**固定置于高注意力区，永不参与自由文本压缩**。
   - 对 Agent Loop 多轮工具轨迹设定 **65% 上下文安全水位线**触发压缩：先抽取新约束写入台账 → 对过程消息做渐进摘要 → **程序化校验实体/引用 ID 是否丢失并强制回填**。
2. **大产物外置与按需加载（`core/context/offloader.py`）**：
   - 已写章节正文、长篇调研综述落盘为独立制品，向后续写作节点仅注入 `{section_id, 200字摘要, 关键符号}` 指针句柄；模型需要对照前文细节时，主动调用 `read_draft_section(section_id, line_range)` 按需读取。
3. **中途改需求优雅中断与局部重规划（`core/context/reconciler.py`）**：
   - 升级现有 `pause_workflow`：当用户在 `drafting` 或 `reviewing` 途中修改 `revision_requests` 或追加需求时，通过 `CancellationToken` 在安全点停机 → **Delta 分类**（局部微调 vs 章节重构）→ **State Reconciliation** 标记受影响章节为 `stale`、保留未受影响已完成章节的 Checkpoint → 增量局部重规划执行。
4. **跨项目长期记忆（`core/context/memory.py`）**：
   - 仅持久化“用户经确认的写作偏好（Programmatic/Semantic）与避坑规则”，新记忆写入前先做相似冲突覆盖（Conflict Resolution），严禁把未经核验的草稿猜测写进长期库。

---

### Phase 5：全链路 Trace/Span 观测 + 离线 Eval 消融评测（对应 Day 10）

**目标**：把所有工程改进转化成**大厂面试官最认的量化对照数据与可演示监控界面**。

1. **树状 Trace & Span 埋点（`core/observability/tracer.py`）**：
   - 为每次工作流生成全局 `trace_id`，每个阶段、Agent Loop 迭代、LLM 请求与工具调用生成带父子关系的 `span_id`（记录延迟 ms、TTFT、输入/输出 Token、估算费用、是否命中缓存、重试/熔断原因），落盘为标准 JSONL 并通过 `backend_api.py` 暴露给前端 **Trace & Cost 面板**。
2. **离线自动化评测套件（`eval/run_eval.py`）**：
   - 准备 10–15 个公开科研/技术综述课题作为固定 Benchmark（覆盖不同学科与复杂指令约束），运行三组消融实验：
     - **Baseline**：原版纯固定 Workflow（无 Agent Loop、无 Hybrid RAG、无 Verifier、全量上下文）；
     - **V1**：接入 Agentic Research + Hybrid RAG + Citation Verifier；
     - **V2**：完整版（再叠加 ConstraintLedger + 外置按需加载 + Harness 熔断）。
   - **重点采集 5 项简历量化指标**：① 引用准确率（Citation Grounding Rate）与幻觉率降幅；② 检索 Recall@5 / MRR 提升；③ 审稿一次性通过率 / 平均改写轮数变化；④ 单篇长文总 Input Token 与美元成本降幅；⑤ 故障注入测试（模拟 API 超时/参数异常）下的死循环拦截率与 Checkpoint 恢复成功率。

---

## 三、分周落地排期（预计 3 周完成高质量上线版）

| 周期 | 核心任务 | 里程碑产出与本地验证标准 |
| :--- | :--- | :--- |
| **第 1 周（Day 1–7）** | 完成 **Phase 1 + Phase 2** | `core/llm.py` 打通双协议 Tool Calling；`core/tools/` + `mcp_server/` 可独立运行；`ResearchAgent` 自主多轮调研跑通；新增单元测试覆盖重复调用拦截、两级熔断与优雅降级。 |
| **第 2 周（Day 8–14）** | 完成 **Phase 3 + Phase 4** | 本地 Hybrid RAG（BM25+Embedding+RRF）上线；`CitationVerifier` 自动拦截幽灵引用；`ConstraintLedger` + 外置按需加载落地，实测记录上下文 Token 压缩比；支持运行中修改约束触发局部增量重规划。 |
| **第 3 周（Day 15–21）** | 完成 **Phase 5 + 压测与面试话术打磨** | `desktop_ui` 展示 Trace 瀑布流与费用归因；跑完 10–15 组课题三阶段消融评测生成真实对比报表；更新 README 架构图与 Demo 录屏，打磨 3 分钟项目深挖讲稿。 |

---

## 四、面试考点覆盖自检表（改造完成后 100% 命中）

| 大厂高频考察方向 | 本项目改造后的真实工程落地对应点 |
| :--- | :--- |
| **Workflow vs Agent 选型** | `workflow.py` 确定性主干锁死合规卡点 + `pre_research/reviewing` 局部自主 ReAct 子循环 |
| **Function Calling & MCP** | `core/llm.py` 原生双协议解析 + `core/tools/registry.py` + `mcp_server/` 标准化暴露 |
| **工具可靠性与并发** | 只读幂等指数退避重试 + 并发度受控派发 + Partial Failure 聚合 + 超长出参清洗 |
| **Harness vs Orchestrator** | `core/agent/loop.py`（编排）与 `core/agent/harness.py`（预算/指纹去重/振荡/熔断/沙箱）严格解耦 |
| **Hybrid RAG & 防幻觉** | 父子切分 + BM25/向量 + RRF + 强制 `[cite:doc_id]` + 确定性 `CitationVerifier` |
| **Context Engineering** | `ConstraintLedger` 先抽白名单防丢失 + 65% 水位摘要 + 章节外置句柄按需加载 + 中途改需求局部重规划 |
| **可观测性与 Eval** | 全链路 `trace_id/span_id` 瀑布流 + Baseline/V1/V2 消融评测量化数据 |
