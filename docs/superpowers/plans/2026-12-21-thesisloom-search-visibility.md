# ThesisLoom Search Visibility Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在保持登录/注册入口优先的前提下，为 ThesisLoom 公网首页补齐可被搜索引擎读取的简短产品内容与 SEO 元数据。

**Architecture:** 仅改未登录入口组件：`LoginModal` 复用原有认证逻辑，并渲染新的公开入口组件；登录后仍进入现有 `AppShell`。公开内容与登录卡片在同一个可滚动全屏容器内，不新增路由。SEO 元数据写入 `index.html`，sitemap 仅更新 `lastmod`。

**Tech Stack:** React 18、TypeScript、Vite、CSS tokens、Go 静态文件服务。

## Global Constraints

- 不改变登录、注册、会话或后端接口。
- 不新增独立页面或路由。
- 不使用虚假评分、用户数、客户 logo、价格或录用承诺。
- 只提交本轮相关文件；当前工作区的其他未提交改动不得进入提交。
- 视觉遵循 `desktop_ui/src/tokens.css`，不新增原始颜色值。

---

### Task 1: 未登录入口与简短公开内容

**Files:**
- Create: `desktop_ui/src/studio/PublicEntry.tsx`
- Create: `desktop_ui/src/studio/public-entry.css`
- Modify: `desktop_ui/src/studio/LoginModal.tsx`

**Interfaces:**
- Consumes: `LoginModal({ onSuccess: (username: string) => void })` 的现有 props 与 `authLogin` / `authRegister`。
- Produces: `PublicEntry({ children }: { children: React.ReactNode })`，负责公开入口布局；登录表单由 `LoginModal` 作为 children 传入。

- [ ] **Step 1: 新建 `PublicEntry.tsx`**

组件输出一个全屏滚动容器：上方是眉题、H1、摘要和三个短标签；下方是三块能力说明和三条 FAQ；`children` 放在登录卡片位置。文案严格使用设计文档中的简短版本。

- [ ] **Step 2: 新建 `public-entry.css`**

使用 `--bg-base`、`--bg-elevated`、`--border`、`--text-1`、`--text-2`、`--text-3`、`--accent`、`--font-sans`、`--font-serif`、`--font-mono` 等 token；桌面双栏、移动端单栏；登录卡片 `position: sticky`，`max-width: 900px` 时恢复静态；容器 `overflow-y: auto` 且 `overscroll-behavior: contain`；无横向溢出。

- [ ] **Step 3: 修改 `LoginModal.tsx`**

保留现有 state、`submit()` 与 `onSuccess`。把原返回的外层弹窗改为 `PublicEntry`，将登录/注册表单作为 `children`；使用 `<form onSubmit>` 替代逐输入框 Enter 处理；为输入框补充 `aria-label` 和 `autoComplete`；保留错误提示和按钮文案。保留 `className="tsl-outline-tabs"`、`tsl-outline-tab`、`tsl-input`、`tsl-btn primary`，避免破坏现有样式。

- [ ] **Step 4: 运行构建**

Run: `npm.cmd run build`（工作目录 `desktop_ui`）
Expected: exit 0。

- [ ] **Step 5: 提交**

```powershell
git add -- desktop_ui/src/studio/PublicEntry.tsx desktop_ui/src/studio/public-entry.css desktop_ui/src/studio/LoginModal.tsx
git commit -m "feat(seo): add search-readable public entry"
```

### Task 2: 搜索元数据与 sitemap 更新时间

**Files:**
- Modify: `desktop_ui/index.html`
- Modify: `desktop_ui/public/sitemap.xml`
- Modify: `desktop_ui/dist/sitemap.xml`

**Interfaces:**
- Consumes: Task 1 的公开 H1、三块能力和三条 FAQ 文案。
- Produces: 与可见内容一致的 title、description、Open Graph、JSON-LD `@graph`、noscript 摘要，以及 `lastmod`。

- [ ] **Step 1: 更新 `index.html` 的 title / description / keywords**

title 使用 `ThesisLoom — AI 论文写作、审稿与科研绘图工作台`；description 写明科研人员、证据起草、中英对照、审稿核查、科研绘图、导出格式与 BYOK；补充 `og:locale`、`og:image`、`twitter:image`。

- [ ] **Step 2: 替换 JSON-LD**

用 `@graph` 包含 `SoftwareApplication`、`WebSite`、`FAQPage`。`FAQPage.mainEntity` 的三问三答必须与 `PublicEntry.tsx` 中三条 FAQ 完全一致；不得加入评分或虚构数据。

- [ ] **Step 3: 添加 noscript 摘要**

在 `<body>` 内加入 `<noscript>`，包含一个 H1、两句话摘要和一个指向 `https://thesisloom.me/llms.txt` 的链接；不复制整段 FAQ，避免重复。

- [ ] **Step 4: 更新 sitemap**

将 `desktop_ui/public/sitemap.xml` 与 `desktop_ui/dist/sitemap.xml` 的 `lastmod` 改为 `2026-12-21`；保留唯一 URL `https://thesisloom.me/`；`robots.txt` 不改。

- [ ] **Step 5: 静态检查与构建**

Run: `npm.cmd run build`（工作目录 `desktop_ui`）
Expected: exit 0，构建后的 `dist/index.html` 与 `dist/sitemap.xml` 包含新内容。

Run: PowerShell XML 解析并确认两个 sitemap 一致、只有一个 URL、`lastmod=2026-12-21`。
Expected: 全部通过。

- [ ] **Step 6: 提交**

```powershell
git add -- desktop_ui/index.html desktop_ui/public/sitemap.xml desktop_ui/dist/sitemap.xml
git commit -m "feat(seo): enrich homepage metadata"
```

### Task 3: 浏览器验证、提交与推送

**Files:**
- No new committed files.
- Screenshot outputs may go to a temporary directory outside the repository.

**Interfaces:**
- Consumes: Task 1/2 的构建结果。
- Produces: 桌面与移动截图、DOM 检查结果、Git 提交与推送记录。

- [ ] **Step 1: 启动本地静态预览并模拟未登录公网状态**

使用构建后的 `dist` 启动本地预览；通过浏览器路由拦截让 `GET /api/auth/me` 返回 `{public_mode:true,authenticated:false,username:""}`，并拦截其他 API 避免写入真实数据。

- [ ] **Step 2: 检查桌面 1440×900**

确认 H1、登录/注册表单、三个短标签可见；记录登录卡片和按钮的 bounding box，确认位于视口内；截图并人工查看。

- [ ] **Step 3: 检查移动 390×844**

确认无横向溢出，登录/注册表单在首屏附近可见；截图并人工查看。

- [ ] **Step 4: 检查 DOM 与 SEO**

确认 `h1` 文本、三块能力、三条 FAQ 存在；确认 `details` 可展开；确认无脚本异常（未登录时后台接口 401 属现有鉴权行为）；确认构建后的 HTML 包含 JSON-LD 与 noscript。

- [ ] **Step 5: 验证提交范围并推送**

Run: `git diff --name-only HEAD~2..HEAD`（或按实际提交数量）
Expected: 只包含本轮相关文件。

Run: `git -c protocol.version=0 -c http.sslBackend=schannel push origin master`
Expected: 推送成功；`git rev-parse HEAD` 与 `git rev-parse origin/master` 相同。

Run: 通过 GitHub API 核对远端 `desktop_ui/src/studio/PublicEntry.tsx` 与 `desktop_ui/index.html` 内容。
Expected: 与本地一致。
