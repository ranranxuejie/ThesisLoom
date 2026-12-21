# ThesisLoom 桌面 EXE 自动发布设计

日期：2026-12-21

## 背景

仓库已有两条构建能力：

- `desktop_ui` 通过 Vite 生成可部署的网页端静态资源 `desktop_ui/dist`。
- `scripts/build_go_exe.ps1` 将网页端资源通过 Go `embed` 编入后端，再用 C# WebView2 启动器封装为单文件 `dist/ThesisLoom.exe`。

当前缺少一个把「构建 → 验证 → GitHub Release」串起来的入口。本次新增本地 PowerShell 发布脚本及其同目录说明，不重复实现打包逻辑。

## 目标

- 提供 `scripts/release/publish-desktop-release.ps1`。
- 默认构建最新网页端并生成单文件 `dist/ThesisLoom.exe`。
- 在隔离临时工作区运行 `ThesisLoom.exe --smoke-check`，验证内嵌后端可启动。
- 创建或更新 GitHub Release，上传 `ThesisLoom.exe`，并核对线上资产大小。
- 支持 `-DryRun`、`-UseExistingFrontend`、`-SkipBuild`、`-SkipSmoke`、`-NotesFile`、`-Prerelease`、`-Draft`、`-AllowDirtySource`。
- 在 `scripts/release/README.md` 写明环境、用法、参数、发布流程、常见问题和回滚方式。

## 非目标

- 不修改 `desktop_ui` 业务代码或现有构建脚本的行为。
- 不自动提交或推送源码，不创建 PR。
- 不实现 GitHub Actions 工作流。
- 不创建 MSI、安装器或 Tauri 安装包；产物保持单文件 `ThesisLoom.exe`。

## 发布流程

1. 校验 git 仓库、origin、工具链和源码输入是否干净（可显式绕过）。
2. 若 `node_modules` 不存在则执行 `npm ci`。
3. 调用 `scripts/build_go_exe.ps1`；使用 `-UseExistingFrontend` 时传入 `-SkipUI`，使用已经构建好的网页端资源。
4. 确认 `dist/ThesisLoom.exe` 存在，计算大小和 SHA-256。
5. 用临时工作区运行 EXE 自检；自检失败则终止，不发布。
6. `-DryRun` 到此结束。
7. 读取 `GH_TOKEN` 并验证 `gh auth status`。
8. 若 Release 已存在，执行 `gh release upload <tag> <exe> --clobber`；否则用 `gh release create` 创建并上传，未指定发布说明时使用 `--generate-notes`。
9. 通过 `gh release view --json` 确认资产名称和大小。

## 参数约定

- `-Tag`：必填，格式为 `v4.7.0` 一类版本标签。
- `-Title`：默认 `ThesisLoom <tag>`。
- `-NotesFile`：可选，文件路径相对于仓库根目录或绝对路径。
- `-Prerelease` / `-Draft`：只在新建 Release 时生效。
- `-AllowDirtySource`：允许用未提交的源码构建，仅用于本地验证或紧急发布。
- `-DryRun`：不要求 GitHub 登录，也不创建 Release。

## 验证标准

- PowerShell 语法检查通过。
- 使用 `-DryRun` 能构建并生成 `dist/ThesisLoom.exe`。
- smoke-check 返回退出码 0 且 stdout 含 `"ok":true`。
- 实际发布后，`gh release view` 中 `ThesisLoom.exe` 资产存在且大小与本地一致。
- README 中的命令可直接复制执行。
