$ErrorActionPreference = "Stop"
$repoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
$targetExe = Join-Path $repoRoot "dist\ThesisLoom.exe"
if (-not (Test-Path $targetExe)) {
  throw "请先运行 scripts\build_go_exe.ps1 生成 dist\ThesisLoom.exe"
}
$desktop = [Environment]::GetFolderPath("Desktop")
$lnkPath = Join-Path $desktop "ThesisLoom Studio.lnk"
$wsh = New-Object -ComObject WScript.Shell
$sc = $wsh.CreateShortcut($lnkPath)
$sc.TargetPath = $targetExe
$sc.WorkingDirectory = Split-Path $targetExe -Parent
$sc.IconLocation = (Join-Path $repoRoot "Thesisloom.ico")
$sc.Description = "ThesisLoom 3.0 Agent Academic Studio"
$sc.Save()
Write-Host ("已创建桌面快捷方式: " + $lnkPath)
