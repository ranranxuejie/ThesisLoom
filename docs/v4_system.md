# ThesisLoom v4：文档树写作系统

v4 把「按章节套固定提示词」的流水线换成**文档树 + 工具驱动的写作 agent**，并补齐附件、上下文预算、写作规范与设置体系。

## 1. 写作引擎（替代逐章固定提示词）

| 旧（v3） | 新（v4） |
| --- | --- |
| `draft_sections` → `RunParallelDraftSwarm` → `buildWriterRequest`：每章一份固定 system/user 模板，只给标题与字数 | Lead 用 `write_paper(goal, constraints, targets, attachment_ids)` 把目标交给 `WriterAgent`；WriterAgent 只有一份通用系统提示，自己 `read_block` / `read_attachment` / `search_knowledge`，分多次 `write_block` / `append_paragraph` 落盘 |
| 章节结构由固定模板决定 | `detect_structure` 从材料中**自由识别标题**（5–9 节），可随时 `edit_document` 增删标题 |
| 章节正文互相看不到 | 每次写作注入「前文交接摘要」+ 全文大纲 + 术语/数字约束 |
| 3,500 tokens 静默截断、状态仍标 drafted | 输出上限跟随设置（默认 8192），未调用 `finish` 会显式报告「可能被截断」；正文 < 120 字不判成稿 |

核心代码：`internal/writer`（document.go / agent.go）、`internal/swarm/document.go`。

## 2. 附件（拖入 → 解析 → 定位描述 → 按任务选择）

- 输入区支持**拖拽 / 粘贴 / 文件选择**，上传即落盘并抽取正文（txt/md/csv/tex/json/bib/html/docx/pptx/xlsx/pdf）。
- 每份附件生成**模型定位描述**：`summary / kind / key_facts / use_for / locators（表 3、§4.2、p.7…）`，前端可展开查看。
- 附件进入「本轮上下文」需显式勾选；WriterAgent 通过 `list_attachments` / `read_attachment` 按任务自取片段，避免无关文件挤占上下文。
- 附件库整页：拖拽区、状态、重新分析、删除。

核心代码：`internal/attach`、`desktop_ui/src/studio/AttachmentTray.tsx`、`AttachmentsView.tsx`、`Composer.tsx`。

## 3. 上下文预算与超参数

`settings.json`（工作区根目录）是唯一事实来源，默认值：

- 上下文窗口 **1,000,000 tokens**（设置页可改 128K–2M），压缩水位 75%，输出上限 8192。
- 单轮最大步数 16、工具重试 2、模型重试 2、单次调用超时 110s、工具超时 90s、单轮墙钟 900s、单轮 token 400k、成本上限 $5、并发 3、温度 0.3。
- 记忆：自动记住、每轮注入 12 条、情景记忆 3 条。
- 外观：`font_scale`（0.85–1.6，默认 1.15）驱动 `html { zoom }`，即时生效。

设置页为独立大页面（模型与接入 / 上下文预算 / 运行与重试 / 外观 / 记忆 / 诊断），保存后立即生效。

## 4. 写作规范与长期记忆

- `standards/` 保存成篇规范：内置**王教授论文修改审稿框架**（professor-wang-paper-revision-advisor skill 全文）、论文论证骨架、三遍改稿法、IEEE 投稿红线。
- 支持新建 / 编辑 / 导入 .md / 启停 / 删除；启用项每轮注入写作与审稿提示（超出预算时可用 `read_standard` 读全文）。
- 长期记忆（零散偏好）与规范库同页管理；用户说「记住…」时自动写入并可在此纠正。

核心代码：`internal/standards`、`desktop_ui/src/studio/StandardsView.tsx`。

## 5. 论文画布

- 左侧可折叠目录树：章节 / 子标题 / 字数 / 状态点，点击跳转。
- 正文按块渲染，逐块编辑保存；`识别标题` 重建结构、`+ 章节`、`生成未完成部分`、`整篇预览`、Diff 抽屉。
- 每个标题块可折叠（段落随之隐藏），支持重命名、插入子标题、删除块、AI 改写单块。

## 6. 接口

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET/POST | `/api/v4/settings` | 读取 / 局部更新全局设置 |
| GET | `/api/v4/attachments?project=` | 附件库 |
| POST | `/api/v4/attachments/upload` | base64 上传（≤25MB），自动解析 + 定位描述 |
| POST | `/api/v4/attachments/describe` | 重新生成定位描述 |
| POST | `/api/v4/attachments/delete` / `active` | 删除 / 设置本轮附件 |
| GET | `/api/v4/document?project=` | 文档树（blocks + stats） |
| POST | `/api/v4/document/block` / `insert` / `section` / `section/add` / `delete` / `structure` / `write` | 块编辑 / 插标题 / 整节替换 / 加章节 / 删块 / 识别结构 / 交给写作 agent |
| GET | `/api/v4/standards` | 规范库（含全文） |
| POST | `/api/v4/standards/save` / `toggle` / `delete` / `import` | 规范管理 |

## 7. 验证

- `go test ./...` 全绿；`npx tsc --noEmit` 通过。
- 端到端：以虚构的 SemiGNN 实验材料新建项目，两轮对话内产出 7 章 1.5 万字初稿（摘要/引言/相关工作/方法/实验/讨论/结论），数字逐字来自材料，无截断，最终回复列出「已成稿 / 仍缺引用与图注」。
- UI：Playwright 1440×900 逐页截图，无 console error，正文 15px，状态栏 3 项，无横向溢出。
