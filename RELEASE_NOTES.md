# ThesisLoom v3.2.0 — PaperHarness

发布日期：2026-12-16

这一版把 ThesisLoom 从「可观察的论文写作工作流」升级为**论文领域的 Agent Harness**：
harness 工程对齐 DeepSeek Harness（DSH），领域层用确定性替代概率。

## 下载即用

- `ThesisLoom.exe`（约 12 MB，单文件，含图标）：双击启动原生窗口（WebView2），无需 Python/Node，后端与前端全部内嵌。
- 首次启动在 `%LOCALAPPDATA%\ThesisLoom\workspace` 建工作区；若 exe 位于含 `projects/` 的目录旁，则直接使用该目录。
- 自检：`ThesisLoom.exe --smoke-check`（退出码 0 表示后端就绪）。

## 亮点

### 1. 双模型指挥：贵的做规划，便宜的做执行
- **规划模型**（planner）负责拆解任务、工具决策、对话与审稿判断；
- **执行模型**（executor）按已拆好的精准指令写作、改稿、抽卡、压缩上下文；
- 兜底链 `executor → fast_model → planner`，面板里显示两个模型各自的调用次数与 token 用量。

### 2. 多套 API 配置，随时切换
- 支持保存多套「接入配置」（名称 + 接入方式 + base_url + key + 双模型），一键应用；
- 接入方式只有两类：**DeepSeek 官方**（`https://api.deepseek.com`）与 **OpenAI 兼容**（预置同济 `https://agi.tongji.edu.cn/v1`）；
- 已彻底移除历史内置测试代理（acai），base_url 由用户配置，密钥只存本机（`model_profiles.json`，0600）。

### 3. 三栏 Agent 工作台
左栏项目列表与本会话资产；中栏对话流（工具调用内联折叠、思考折叠、Diff 决策）与论文画布/证据/审稿/导出；右栏 Run Console（计划 / 智能体 / 任务 / 上下文 / 记忆 / 轨迹）；底部状态栏。

### 4. PaperHarness：对齐 DSH 的六个机制
分节增量系统提示（11 段、只发变化段、压缩后重建）、压力式压缩（`min(W×ratio, W−O−B)`、保留尾部 16%）、零成本裁剪（>8KB 工具结果 head/tail）、收件箱三档插话（steer / queue / interrupt）、任务板（revision CAS + 依赖 + 写作用域）、结构化交接（章节摘要 + 引用 + 待办，全文不回传）。

### 5. 论文领域的确定性（DSH + 写作 skill 做不到）
- 四层记忆：用户规则 / 项目 `memory/project.md` / 章节交接 / 情景记忆，带相似合并；
- 混合检索 + 三个领域检索单元：`search_claims`、`search_past_decisions`、`search_memory`；
- 引用核验（幽灵引用、跨语言正确判定）、数值保真审计、章节级 Diff 审批；
- LaTeX / DOCX / BibTeX / Rebuttal 导出与图表生成。

## 端到端实测（真实模型）

一个真实课题从素材到成稿：4 轮对话、39 次工具调用、207k tokens、43 篇文献卡、成稿 12.5k 字、1 轮 3 视角审稿、引用核验 26/26 与 28/29、docx/tex 导出成功。完整截图与数据见 README「真实用例走查」。

## 升级注意

- v2.x 的 Python 实现已完全移除，仓库为纯 Go + React。
- `inputs.json` 里的 `model_api_key` 若曾指向第三方中转，请更新为 DeepSeek 官方或 OpenAI 兼容端点。
- 历史提交中可能残留过测试密钥，建议轮换曾用过的 key。

## 已知限制

- 成本显示依赖 provider 定价表，校内平台无定价时显示 `$0.0000`；
- 审稿面板/图表/卡片抽取的 token 用量暂未计入双模型账本（在子包内调用 LLM）；
- 计划面板按工具调用生成，尚未支持「人工编辑计划后再执行」。
