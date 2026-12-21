# ThesisLoom 桌面 EXE 自动发布

这个目录提供一个本地 PowerShell 发布脚本，把已经构建好的 ThesisLoom 网页端封装成本地单文件 EXE，并自动上传到 GitHub Release。

## 脚本做什么

`publish-desktop-release.ps1` 复用仓库现有的打包链路，不重新实现业务逻辑：

1. 检查仓库、GitHub remote、工具链与源码输入。
2. 如果缺少 `desktop_ui/node_modules`，先执行 `npm ci`。
3. 调用 `scripts/build_go_exe.ps1`：
   - 构建 `desktop_ui/dist` 网页端；
   - 将网页端静态资源通过 Go `embed` 编入后端；
   - 将 Go 后端与 WebView2 运行库通过 C# 启动器封装成单文件 `dist/ThesisLoom.exe`。
4. 计算 EXE 大小和 SHA-256。
5. 在临时工作区运行 `ThesisLoom.exe --smoke-check`，确认内嵌后端能正常启动。
6. 用 `gh release create` 创建 Release，或用 `gh release upload --clobber` 更新已有 Release 的资产。
7. 再通过 `gh release view --json` 核对线上资产名称和大小。

脚本**不会**提交源码、创建 PR 或自动推高源码分支；它只会在 GitHub 上创建 Release 和对应 tag。

## 环境要求

- Windows 10/11
- Windows PowerShell 5.1 或 PowerShell 7+
- Node.js 18+ 与 npm
- Go 1.24+
- .NET Framework 4 的 `csc.exe`（现有 `scripts/build_go_exe.ps1` 会查找）
- `launcher/webview2` 下的 WebView2 运行库（仓库已包含）
- GitHub CLI `gh`
- 一个带 `repo` 权限的 GitHub Token，放在环境变量 `GH_TOKEN`
- `git remote origin` 指向 GitHub 仓库

## 最常用命令

在仓库根目录运行（Windows 自带 PowerShell 即可）：

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\release\publish-desktop-release.ps1 -Tag v4.7.0
```

如果已经安装 PowerShell 7，也可以把 `powershell.exe -NoProfile -ExecutionPolicy Bypass -File` 换成 `pwsh -File`。

默认行为：

- Release 标题：`ThesisLoom v4.7.0`
- 发布说明：GitHub 自动生成（`--generate-notes`）
- 资产名：`ThesisLoom.exe`
- 产物：`dist/ThesisLoom.exe`

如果 Release 已存在，脚本会用 `--clobber` 替换同名资产；不会改写已有 Release 的标题、说明或目标提交。

## 先验证但不发布

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\release\publish-desktop-release.ps1 -Tag v4.7.0 -DryRun
```

`-DryRun` 会执行源码检查、构建和 smoke-check，但不会要求 `gh` 登录，也不会创建或修改 GitHub Release。

## 使用已构建好的网页端

如果 `desktop_ui/dist` 已经是你要发布的前端构建结果，可以跳过前端重新构建：

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\release\publish-desktop-release.ps1 -Tag v4.7.0 -UseExistingFrontend
```

脚本仍会重新编译 Go 后端和单文件 EXE，只跳过 `npm run build`。若 `desktop_ui/dist/index.html` 不存在，脚本会直接报错。

如果 `dist/ThesisLoom.exe` 已经生成，只需要上传：

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File .\scripts\release\publish-desktop-release.ps1 -Tag v4.7.0 -SkipBuild
```

`-SkipBuild` 不需要 npm / Go 工具链，也不要求构建源码干净；它只检查现有 EXE、运行 smoke-check 并上传。

## 参数

| 参数 | 说明 |
| --- | --- |
| `-Tag` | **必填**，Release 标签，格式如 `v4.7.0` |
| `-Title` | Release 标题，默认 `ThesisLoom <Tag>` |
| `-NotesFile` | 自定义发布说明文件，支持绝对路径或相对仓库根目录的路径 |
| `-Prerelease` | 标记为预发布；只在新建 Release 时生效 |
| `-Draft` | 创建为草稿；只在新建 Release 时生效 |
| `-UseExistingFrontend` | 直接使用现有 `desktop_ui/dist`，跳过前端构建 |
| `-SkipBuild` | 直接使用现有 `dist/ThesisLoom.exe`，跳过全部构建 |
| `-SkipSmoke` | 跳过 `--smoke-check`（不推荐正式发布时使用） |
| `-DryRun` | 只构建和验证，不发布 |
| `-AllowDirtySource` | 允许用未提交的构建输入构建（仅建议本地验证或紧急发布） |

## 源码清洁检查

脚本会检查构建输入目录和文件（`desktop_ui/src`、`desktop_ui/public`、`cmd`、`internal`、`launcher` 等）是否有未提交改动。以下生成物或运行数据不会被当作源码脏改动：

- `desktop_ui/dist`
- `launcher/build`
- `dist`
- `projects/`
- `inputs/`
- `writing_profile.json`
- `desktop_ui/src-tauri/bin`

如果源码确实有未提交改动，先提交或 stash。确实需要带着未提交源码构建时，显式加 `-AllowDirtySource`。发布 tag 默认指向当前 `HEAD`，请先确认 `git log -1` 是你想发布的提交。

如果当前工作区有别人的未提交改动、但你想严格按已提交版本发布，建议在一个干净的 Git worktree 中运行脚本，避免把未提交源码打进 EXE：

```powershell
git worktree add --detach ..\ThesisLoom-release HEAD
# 进入 worktree 后确保 desktop_ui\node_modules 存在，再运行发布脚本
```

## GH_TOKEN

脚本会优先使用当前进程的 `GH_TOKEN`，没有时再读取用户级环境变量。首次设置示例：

```powershell
[Environment]::SetEnvironmentVariable("GH_TOKEN", "<your-token>", "User")
```

不要把手写 token 放进仓库文件、README 或命令行历史。脚本只检查认证状态，不会打印 token。

## 成功后的检查

脚本会自动核对线上资产大小。也可以手动检查：

```powershell
gh release view v4.7.0 --json tagName,url,assets,isDraft,isPrerelease
Get-FileHash .\dist\ThesisLoom.exe -Algorithm SHA256
```

`assets` 里应有一个名为 `ThesisLoom.exe` 的文件，大小与本地 `dist/ThesisLoom.exe` 一致。

## 常见问题

### `Required command not found: gh`

安装 GitHub CLI 并确认 `gh --version` 可用。

### `GH_TOKEN is not set` 或 `GitHub CLI is not authenticated`

设置带 `repo` 权限的 `GH_TOKEN`，或在当前终端执行 `gh auth login` 后重试。

### `Build inputs are dirty`

先提交或 stash 源码改动。若只是本地验证，使用 `-DryRun -AllowDirtySource`。

### `Smoke check failed`

脚本不会上传失败的 EXE。查看终端里的 stdout / stderr；常见原因是端口占用、内嵌后端启动失败或当前 Windows 环境缺少 WebView2 运行时。先在本地执行 `dist\ThesisLoom.exe --smoke-check` 排查。

### `Release already exists`

脚本会复用该 Release 并替换 `ThesisLoom.exe`。如果要发新版本，换一个新的 `-Tag`。如果要删除错误发布的版本：

```powershell
gh release delete v4.7.0 --yes --delete-tag
```

### 本脚本和 `scripts/build_go_exe.ps1` 的区别

`build_go_exe.ps1` 只负责生成 `dist/ThesisLoom.exe`；本脚本负责在它之前做前置检查，在它之后做 smoke-check、GitHub Release 发布和线上资产校验。
