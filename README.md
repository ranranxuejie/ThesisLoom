# ThesisLoom

<p align="center">
  <a href="https://thesisloom.me/"><strong>🌐 立即在线体验 ThesisLoom：https://thesisloom.me/</strong></a>
</p>

> **官网体验地址：[https://thesisloom.me/](https://thesisloom.me/)** — 无需安装，打开浏览器即可使用完整 Web 工作台。

ThesisLoom（v4.8.3）是一个 AI 原生的全流程科研论文协作工作台，同时支持**本地单文件桌面端**（Windows WebView2）与**公网多用户 Web 工作台**（BYOK 隐私隔离模式）。它不是「一次性吐出全文」的黑盒生成器，而是一条**证据可溯源、过程可观察、人机可交互确认、可随时审阅批注**的论文工程流水线。

| 暗色主题（默认） | 亮色主题 |
| :---: | :---: |
| ![暗色主题](docs/images/ui-color-dark.png) | ![亮色主题](docs/images/ui-color-light.png) |

## 核心特性（v4.8.3）

### 1. 动笔前交互式决策征询（Codex 风格）
- 用户首次发起新论文撰写任务时，系统先提示「正在理解您的需求与附件，并准备关键确认问题…」，随后由 Thesis Architect 调用 `ask_user_clarification` 弹出逐题翻页的**决策征询窗口**（`< 1 of N >`）：支持单选/多选、推荐标记、`↑`/`↓`/`Enter`/`Esc` 快捷键与每题末尾**手写补充栏**。它不是考试或知识测验，没有正确答案、不判分。
- 确认目标投稿期刊/会议后，系统自动查询**全局期刊模板库**（`venue_templates_library/`）：命中则直接绑定为本项目默认导出模板；未命中则在后台自动调用动态模板中心生成并缓存入库，后续项目零等待复用。

### 2. 多智能体全周期写作与双模型路由
- **规划 + 执行 + 独立审稿三角色分工**：规划模型（如 DeepSeek-V4.1-Flash / Claude）负责任务拆解、工具编排与审稿判断；执行模型负责分节起草、局部改写、卡片抽取与上下文压缩；独立审稿模型可选异构配置避免同源盲区。
- **附件库与代码目录精读**：支持 PDF / Word / PPT / Excel / Markdown / LaTeX / BibTeX 上传（基于 XHR 的真实百分比进度反馈），上传后自动生成结构化定位描述（`summary` / `key_facts` / `use_for` / `locators`）；本地模式可直接精读实验代码与结果目录。
- **混合检索与引文可解析核验**：内置项目级 Hybrid RAG（BM25 + Dense + RRF）与确定性引用核验，标记幽灵引用与数值冲突。
- **项目预设与规范按需加载**：新建项目可选中文/英文学位论文、中文期刊、IEEE 英文或空白预设，自动切换章节骨架、语言、引用样式与导出模板；长写作规范按任务类别注入，普通对话不再每轮携带完整改稿框架。
- **证据语义分层**：声明图明确区分「引文已解析」「数值已见材料」「未找到来源」「未检查」，不再把“能匹配 cite key”展示成“已核验语义支持”。

### 3. AI 自主触发的 Python 出版级科研绘图
- Thesis Architect 在撰写或审改实验章节时主动判断图表类型：定量结果图（误差增长曲线、动能谱、缩放 Pareto 前沿、路由热力图、对比柱状图等）直接编写基于内置 `editorial_theme` 的 `matplotlib`/`numpy` 脚本生成 **300 DPI PNG + SVG** 并自动嵌入正文；仅概念架构示意图保留结构化占位符与 AI 绘图提示词。

### 4. 双语对照论文画布与划词批注
- **上下文感知英中对照翻译**：一键将英文稿件全篇翻译为简体中文对照本，结合全文大纲、原始素材与文献卡锁定领域术语，保留 LaTeX 公式、表格、图片与引用键，支持单语/双栏实时切换。
- **交互式划词/光标批注**：选中正文即可浮现气泡触发批注，正文保留 `#编号` 锚点角标可一键定位右侧抽屉；AI 逐条处理批注时按改动范围自适应回看更长上下文，生成可逐条 Accept / Reject 的 Diff 补丁。

### 5. 出版元数据、动态期刊模板与导出核查
- **对话式采集出版信息**：在对话中提及的作者、机构、通讯邮箱、关键词、基金、致谢、利益冲突、数据可用性声明会自动调用 `update_paper_metadata` 结构化落盘；每轮初稿完成后也会主动提醒补充。
- **纯净导出视图**：按能力分级展示导出格式——Markdown 为稳定格式，HTML 预览 / Word / LaTeX / BibTeX 标为 Beta，服务端 PDF 暂不可用；同时提供**导出前关键信息核查**（标题、摘要字数、关键词、章节结构与作者/声明完整度）。

### 6. 公网多用户模式（BYOK）与内置示例项目
- 启用 `THESISLOOM_PUBLIC_MODE=1` 后，开启账号登录/注册、会话隔离与项目目录隔离（`u_<username>__<project>`），配合全局 `gzip` 压缩降低公网传输延迟。
- **严格 BYOK（自带 API Key）**：访客的 API Key 仅保存在各自浏览器的 `localStorage`（`thesisloom:profile-keys` / `thesisloom:v3-runtime`），绝不落盘服务端共享配置，也绝不回落至宿主机环境变量。
- 公网模式禁用服务器目录导入（`import-dir`）与服务端模型配置档；模型配置元数据保存在浏览器 `thesisloom:local-profiles`，启动时自动清理历史 `model_profiles.json` / `inputs.json` 中的 Key。
- **新用户自动发放示例项目**：首次注册/登录自动拷贝一份脱敏的 **OmniPhys-MoE** 完整演示项目（7 章约 4.2 万字，取自 6 模型一致性评测中综合最佳的 MiniMax-M3.1-Flash 成稿；含 4 幅真实 Python 绘制的结果图 + 3 幅结构化占位符/AI 绘图提示词；标题、摘要与实验章节明确标注为**虚构示例数据**）。公网模式下示例只读，可在顶部“复制为我的项目”后自由编辑、翻译、批注或删除。
- **管理员后台**：与普通用户共用同一个登录入口。管理员登录后自动进入「管理后台」，可查看全部注册用户名、各自项目名/论文标题/字数/更新时间；页面只读，不返回密码哈希、盐或 API Key。管理员账号可通过用户名 `admin`、`users.json` 中 `role: "admin"` 或环境变量 `THESISLOOM_ADMIN_USERS=alice,bob` 指定；接口 `/api/admin/overview` 对非管理员返回 403。

### 7. 统一配色系统与 Agent IDE 交互规范
- 界面统一为「黑白灰 + 单一墨蓝强调色 + 唯一安全例外红」，唯一色值来源为 `desktop_ui/src/tokens.css`（详见 [`docs/color-system.md`](docs/color-system.md)）。
- 运行 `npm run check:colors` 校验 token、magic hex 与 WCAG AA 4.5:1 对比度；`npm run build` 已自动前置该守卫。
- 落实 M02–M14 布局与交互准则：顶栏 `⌘K` 搜索胶囊与零表单控件、主视图标签收敛（5 个一级项 + `更多 ⌄` 下拉）、左右侧栏折叠状态持久化且展开按钮零遮挡、对话流 `max-width: 760px` 居中阅读宽、Markdown 标题/引用/超 12 行自动折叠代码块、不抢滚动 + 「回到底部 ↓」胶囊、固定高度操作栏防抖动、计划单步手风琴展开、状态栏 `tabular-nums` 与一键复制 Trace ID、用户消息头像与用户名显示及流式不吞消息、全站去 emoji。

### 8. 向用户征询意见的选择窗口
- 当 Thesis Architect 面临多种可行方案、需求不明确或重大取舍时，调用 `ask_user_clarification` 在对话流内弹出选择窗口：支持单选/多选、推荐标记、手写补充与逐题翻页。
- 选择窗口没有“正确答案”、不判分、不显示解析；用户的选择会作为明确指令回传给智能体，要求严格按用户决定执行，不得擅自替换或忽略。
- 适用于选题方向、章节范围、图表策略、修改力度、投稿策略等决策；用户明确授权“你决定/直接开始”时才可跳过。

### 9. 关于页
- 「更多 → 关于」展示当前版本号（读取 `desktop_ui/package.json`）、应用简介、开发者 `xiuran©` 与 GitHub 源代码地址；支持一键复制地址和打开仓库。

### 10. 导出前关键信息核查（可编辑表单）
- 导出页的核查区直接变为可填写表单：作者、机构、关键词均支持逐项添加、修改和删除；作者单位通过下拉框关联机构，关键词数量不限并自动去重。
- 论文标题与摘要仍作为核查状态展示，可一键跳转论文画布修改；保存元数据后会立即刷新导出前提示和期刊模板。

### 11. 登录入口重构
- 登录页采用冷灰白工程网格、靛蓝环境光与毛玻璃卡片；顶部提供简体中文、帮助中心与 GitHub 入口，左侧为品牌叙事、多源证据流转架构图与 A/B/C 特性卡片。
- 登录/注册使用胶囊分段控制器，支持密码显隐、记住登录状态、BYOK 提示、机构 SSO 与 GitHub 入口；常见问题收纳进帮助中心弹层，保证 1440×900 桌面端一屏呈现核心价值与登录入口；移动端单栏优先展示登录卡片并自适应标题与卡片头部。

### 12. 对话与画布并排、可调侧边栏
- 顶栏「对话」与「论文画布」可同时选中：同时选中时左右并排，再次点击其中一项取消选中并只显示另一项；单独选中时各自显示。窄屏自动上下堆叠，画布隐藏侧边大纲以保留正文宽度。
- 左侧项目栏右边缘可拖动调整宽度（220–400px），双击恢复默认，也支持 `←/→`、`Home/End` 键盘调节；宽度保存在浏览器本地。
- 视图切换、并排与单栏切换时保留左右侧栏的展开/收起状态，不再自动收起用户手动展开的侧栏。

### 13. 侧边栏文档与附件缩略列表
- 左侧项目栏底部、账号区上方新增可折叠面板，按「文档」「附件」分组展示缩略图标、标题、字数/文件类型与大小。
- 点击文档条目进入论文画布，点击附件条目进入附件库；折叠状态保存在浏览器本地。

### 14. 子智能体对话
- 主对话在 Thesis Architect 派发子智能体时显示「子智能体调用记录」卡片，右侧「智能体」面板的每张卡片也提供「查看对话」入口。
- 子智能体对话采用聊天式弹层：Thesis Architect 发起任务，子智能体回答，展示状态、工具调用、实时更新与交付内容；覆盖写作、调研、补丁、审稿、绘图、一致性审计与自定义专家。

### 15. 批注与 Diff 等待反馈
- 批注处理支持并发（最多 4 条，沿用并发设置），界面显示 spinner、进度条与逐条「AI 审阅中」状态；单条处理也有持续等待反馈。
- Diff 接受/拒绝在按钮上显示「应用中… / 拒绝中…」动画；决策后直接用接口返回的黑板状态更新界面，避免整工作区刷新，文档树在后台轻量同步。
- 批注状态使用轻量接口刷新，减少等待并保留 AI 回复、补丁与上下文深度的即时展示。

### 16. 旧稿公式兼容渲染
- 论文画布支持没有 `$` / `$$` 定界符的历史公式：自动识别独立公式、多行公式组、`(11)` 式编号与行内公式，并转换为 KaTeX 渲染。
- 兼容 Unicode 上下标、重音字母、希腊字母、函数名和常见数学符号；代码块、引用、URL 与已有标准 LaTeX 不受影响。
- 标准 LaTeX 的 `\tag{}` 只显示一次编号；公式大纲同步识别旧稿公式，长公式在窄栏内横向滚动且编号保持可见。

### 17. 用户反馈
- 非管理员在顶栏原「管理后台」位置看到「反馈」按钮，「更多」菜单同位置也可进入，支持 `Ctrl/⌘ + 8`。
- 反馈弹窗支持文字与最多 4 张图片（PNG / JPG / WebP / GIF，单张不超过 5MB），提供缩略图预览、移除与提交校验。
- 管理员后台新增「用户反馈」页签，可查看提交者、时间、页面、文字与图片；反馈接口仅管理员可读取。

### 18. 新用户 API Key 引导
- 公网模式新注册用户首次进入工作台时，会先弹出「先配置模型 API Key」引导窗口，填写接入方式、API Key、Base URL 与模型名称后即可开始使用。
- 引导支持 DeepSeek 官方与 OpenAI 兼容接入，提供显示/隐藏密钥、输入校验与「稍后配置」入口。
- 每个账号的 API Key 独立保存在当前浏览器，不写入服务器配置；同一浏览器切换账号时不会沿用上一位用户的密钥。

## 系统架构概览

```mermaid
flowchart LR
    UI["desktop_ui (React + Vite + TS)\n三栏 Agent Studio · tokens.css 色彩守卫"] -->|HTTP / gzip / SSE| API["internal/api\n认证隔离 · 项目路由 · 澄清提交 · 导出"]
    API --> AUTH["internal/auth\nHMAC 会话 · u_<user>__<proj> 隔离"]
    API --> SWARM["internal/swarm\nThesis Architect · 双模型路由 · 翻译/批注"]
    SWARM --> RAG["internal/rag & internal/attach\nHybrid RAG · 附件定位描述 · 引用核验"]
    SWARM --> PY["internal/pyexec\nPython 数值验算 & editorial_theme 绘图"]
    SWARM --> PUB["internal/publish\n全局期刊模板库 · PDF/DOCX/LaTeX 导出"]
    SWARM --> VER["internal/verify & internal/agent\n一致性守卫 · Harness 预算与熔断"]
```

## 快速开始

### 1. 下载单文件桌面版（Windows）
从 [Releases](https://github.com/ranranxuejie/ThesisLoom/releases) 下载 `ThesisLoom.exe`，双击启动即可（内置 Go 后端与前端静态资源，基于 WebView2 渲染）：
- 首次启动自动创建工作区 `%LOCALAPPDATA%\ThesisLoom\workspace`（若 exe 同级存在 `projects/` 则直接使用）。
- 自检启动：`ThesisLoom.exe --smoke-check`

### 2. 本地源码运行（调试模式）
依赖：Go 1.24+（零第三方 Go 依赖）、Node.js 18+；如需 Python 自动科研绘图，请准备 Python 3 并安装 `matplotlib` 与 `numpy`。

```powershell
# 终端 1：启动 Go 后端（本地模式，不开启账号隔离）
go run ./cmd/thesisloom -no-ui -port 18765

# 终端 2：启动 Vite 前端（默认连接 http://127.0.0.1:18765）
cd desktop_ui
npm.cmd install
npm.cmd run dev -- --host 127.0.0.1 --port 1510
```

浏览器打开 `http://127.0.0.1:1510`；也可直接编译独立可执行文件：

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build_go_exe.ps1
.\dist\ThesisLoom.exe
```

### 3. 公网多用户部署（BYOK + Cloudflare Tunnel）
在已配置好 `cloudflared` 命名隧道的机器上，一键拉起公网模式服务与隧道：

```powershell
powershell -ExecutionPolicy Bypass -File .\start_public.ps1 -Rebuild
```

> 说明：公网模式下请务必保持 `THESISLOOM_PUBLIC_MODE=1`（脚本已内置），确保访客仅使用各自浏览器本地保存的 API Key。若需让校内用户使用校内端点（如 `https://agi.tongji.edu.cn/v1`），服务器本身需处于校内网或已连通校园 VPN；公网用户建议直接使用 DeepSeek 官方 / OpenAI / OpenRouter 等公网端点。

### 4. 24 小时服务器无人值守自动更新
本机开发机执行 `git push` 后，24 小时 Windows 服务器可通过计划任务每 **5 分钟** 自动检测 GitHub 更新、清理 `desktop_ui/dist` 本地构建缓存、`git pull --ff-only`、按需 `npm ci`、重编译前后端并拉起 `ThesisLoomPublic.exe` 与 `cloudflared` 看门狗：

```powershell
# 在 24h 服务器仓库根目录执行一次即可注册计划任务并完成首次部署
powershell -ExecutionPolicy Bypass -File .\register_24h_autoupdate.ps1
# 若服务器访问 GitHub 需要走代理，可传 -Proxy：
# powershell -ExecutionPolicy Bypass -File .\register_24h_autoupdate.ps1 -Proxy "http://127.0.0.1:7897"
```

将开发机 `~/.cloudflared/` 下的 `cert.pem`、`config.yml` 和 `<tunnel-id>.json` 复制到服务器对应目录并更新 `credentials-file` 路径后，脚本会自动读取 `config.yml` 中的 tunnel UUID 启动隧道，日志记录在 `deploy_24h.log`。

## 快捷键一览

| 快捷键 | 功能 |
| :--- | :--- |
| `Ctrl/⌘ + K` | 打开命令面板 |
| `Ctrl/⌘ + B` | 折叠/展开左侧项目栏（状态自动持久化） |
| `Ctrl/⌘ + J` | 折叠/展开右侧运行台（状态自动持久化） |
| `Ctrl/⌘ + 1..7` | 快速切换对话、画布、附件库、证据、导出、写作规范、设置；管理员 `Ctrl/⌘ + 8` 打开管理后台，非管理员打开反馈 |
| `↑` / `↓` / `Enter` / `Esc` | 在决策征询选择窗口中切换选项、翻页、确认或跳过 |

## 常用开发与验证命令

```powershell
# 运行 Go 全量单元测试
go test -count=1 ./...

# 前端色彩令牌与对比度守卫 + TypeScript 校验 + 生产构建
cd desktop_ui
npm.cmd run check:colors
npm.cmd run build

# 打包公网模式后端二进制
go build -o launcher/build/ThesisLoomPublic.exe ./cmd/thesisloom

# 启动 MCP Server（stdio / SSE）或运行消融评测
.\dist\ThesisLoomCLI.exe --mcp --transport stdio
.\dist\ThesisLoomCLI.exe --mcp --transport sse --host 127.0.0.1 --port 18770
.\dist\ThesisLoomCLI.exe --eval
```

## 目录速览与延伸阅读

| 路径 | 说明 |
| :--- | :--- |
| `cmd/thesisloom/` | 单文件应用入口（内嵌 `desktop_ui/dist` 与 WebView2 壳） |
| `internal/swarm/` | Thesis Architect 对话循环、双模型路由、翻译、划词批注、澄清工具 |
| `internal/api/` | REST/SSE 服务、认证隔离、项目 CRUD、澄清提交、gzip 压缩 |
| `internal/auth/` | 公网模式注册/登录、HMAC 会话与 `u_<user>__<project>` 隔离 |
| `internal/publish/` | 动态期刊模板与全局缓存库、IEEE PDF / Word / LaTeX / BibTeX 导出 |
| `internal/pyexec/` | Python 验算与内置 `editorial_theme` 顶刊绘图引擎 |
| `desktop_ui/src/tokens.css` | 全站唯一色值与亮/暗双主题令牌源 |
| `demo_template/demo_omniphys_moe/` | 脱敏示例论文项目模板（7 章，含 4 幅 Python 结果图 + 3 幅结构化占位符/AI 绘图提示词） |
| `docs/color-system.md` | 配色系统与对比度规范（UI 开发必读） |
| `docs/ui_page_guide.md` | 页面导览与交互说明 |
| `docs/workflow_stage_architecture.md` | 状态机与阶段架构详解 |
| `docs/build_and_package.md` | 构建与桌面打包说明 |
