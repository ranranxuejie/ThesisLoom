# Desktop Release Automation Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 新增一个本地 PowerShell 脚本，把已构建网页端打包成单文件 EXE，并自动发布到 GitHub Release。

**Architecture:** 脚本放在 `scripts/release/`，复用现有 `scripts/build_go_exe.ps1` 与 `gh release`；同目录 README 说明环境、参数、流程和故障处理。

**Tech Stack:** Windows PowerShell 5.1+、Node/npm、Go、.NET Framework `csc.exe`、WebView2、GitHub CLI。

## Global Constraints

- 不修改现有打包逻辑。
- 不自动提交源码。
- 脚本消息使用 ASCII，兼容 Windows PowerShell 5.1 的编码行为。
- 发布前必须经过 `--smoke-check`。
- 当前已确认的发布标签：`v4.7.0`。

---

### Task 1: 编写发布脚本

**Files:**
- Create: `scripts/release/publish-desktop-release.ps1`

**Interfaces:**
- Consumes: `scripts/build_go_exe.ps1`、`dist/ThesisLoom.exe`、`gh`、`git`。
- Produces: 本地 `dist/ThesisLoom.exe` 与 GitHub Release 资产 `ThesisLoom.exe`。

- [ ] **Step 1: 参数与前置检查**

实现 `Tag`（必填）、`Title`、`NotesFile`、`Prerelease`、`Draft`、`UseExistingFrontend`、`SkipBuild`、`SkipSmoke`、`DryRun`、`AllowDirtySource`。加载用户级 `GH_TOKEN`，设置 `GH_PROMPT_DISABLED=1`，检查 `git` / `npm` / `go` 与 GitHub origin。

- [ ] **Step 2: 源码清洁与构建**

只检查构建输入路径，忽略 `desktop_ui/dist`、`launcher/build`、`dist` 和运行数据。缺少 `node_modules` 时执行 `npm ci`。调用 `scripts/build_go_exe.ps1`；`-UseExistingFrontend` 时传 `-SkipUI`。

- [ ] **Step 3: 产物验证**

检查 `dist/ThesisLoom.exe` 存在并输出大小、SHA-256。创建临时工作区，设置 `THESISLOOM_WORKSPACE_ROOT` 与 `THESISLOOM_SMOKE_HEADLESS=1`，运行 `--smoke-check` 并检查 stdout 含 `"ok":true`，最后清理临时目录并恢复环境变量。

- [ ] **Step 4: GitHub Release**

`-DryRun` 到此退出。否则检查 `gh auth status`；存在 Release 则 `gh release upload --clobber`，不存在则 `gh release create` 并上传。通过 `gh release view --json url,assets` 验证资产名称和字节数。

- [ ] **Step 5: 语法与 dry-run**

Run: `[System.Management.Automation.Language.Parser]::ParseFile(...)` 确认无语法错误。
Run: `pwsh -File scripts/release/publish-desktop-release.ps1 -Tag v4.7.0 -DryRun`
Expected: 构建成功、smoke-check 通过、未创建 Release。

### Task 2: 编写同目录说明

**Files:**
- Create: `scripts/release/README.md`

- [ ] **Step 1: 写入说明**

包含脚本作用、打包链路、环境要求、实际发布命令、dry-run 命令、参数表、产物位置、验证步骤、GH_TOKEN 设置、已有 Release 的覆盖行为、常见错误和回滚方法。

### Task 3: 提交、发布并核对

**Files:**
- No new committed files.

- [ ] **Step 1: 提交脚本和说明**

```powershell
git add -- scripts/release/publish-desktop-release.ps1 scripts/release/README.md
git commit -m "feat(release): automate desktop EXE publishing"
```

- [ ] **Step 2: 实际发布 v4.7.0**

Run: `pwsh -File scripts/release/publish-desktop-release.ps1 -Tag v4.7.0`
Expected: Release 创建成功，`ThesisLoom.exe` 上传成功。

- [ ] **Step 3: 核对线上资产**

Run: `gh release view v4.7.0 --json url,assets,tagName,isDraft,isPrerelease`
Expected: `ThesisLoom.exe` 存在，大小与本地 `dist/ThesisLoom.exe` 相同。
