# ThesisLoom Docs 导航

本目录面向希望深入理解 ThesisLoom 机制、或准备参与开发的用户。

如果你是首次接触 ThesisLoom、只想直接使用 release 安装包，请先阅读仓库根目录 README。

## 建议阅读顺序

1. **[color-system.md](color-system.md)（UI / 组件开发必读：极简配色规范、token 与验收）**
2. ui_page_guide.md（v3.1 三栏工作台导览）
3. workflow_stage_architecture.md
4. build_and_package.md
5. superpowers/specs/2026-12-16-thesisloom-agent-studio-design.md（v3.1 设计契约）
6. superpowers/specs/2026-12-16-thesisloom-paperharness-design.md（v3.2 与 DSH 对齐的 harness 设计）

## 文档分工

1. 仓库 README：产品介绍与 release 用户上手。
2. **[docs/color-system.md](color-system.md)：唯一配色规范（tokens.css、强调色合法位置、状态灰阶、组件映射、check:colors 守卫、验收清单）。新增或修改组件前先读。**
3. docs/workflow_stage_architecture.md：状态机阶段、断点恢复、人工动作、运行时文件。
4. docs/build_and_package.md：开发者构建与打包流程。
5. docs/ui_page_guide.md：桌面端三栏工作台的页面导览、快捷键与窄屏行为。
6. docs/superpowers/specs/2026-12-16-thesisloom-agent-studio-design.md：v3.1 布局、数据契约、算法参数与验证方案。
7. docs/agent_upgrade_plan.md：v2.0 Agent 架构升级（Harness / RAG / Context Engineering / Eval）规划。
8. docs/superpowers/specs/2026-12-16-thesisloom-paperharness-design.md：v3.2 分节提示、压力式压缩、收件箱、任务板、结构化交接、四层记忆的机制与参数。
