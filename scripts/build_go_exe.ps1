param(
  [switch]$SkipUI,
  [switch]$WithCLI
)

$ErrorActionPreference = "Stop"
$repoRoot = Resolve-Path (Join-Path $PSScriptRoot "..")
Set-Location $repoRoot

$goExe = "C:\Program Files\Go\bin\go.exe"
if (-not (Test-Path $goExe)) {
  $cmd = Get-Command go -ErrorAction SilentlyContinue
  if ($cmd) { $goExe = $cmd.Source } else { throw "Go compiler not found" }
}
$env:Path = (Split-Path $goExe -Parent) + ";" + $env:Path

$distIndex = Join-Path $repoRoot "desktop_ui\dist\index.html"
if (-not $SkipUI -or (-not (Test-Path $distIndex))) {
  Write-Host "[build] building desktop_ui dist via npm.cmd..."
  Push-Location (Join-Path $repoRoot "desktop_ui")
  try {
    & npm.cmd run build
    if ($LASTEXITCODE -ne 0) { throw "Frontend build failed" }
  } finally {
    Pop-Location
  }
}

$distDir = Join-Path $repoRoot "dist"
$buildStage = Join-Path $repoRoot "launcher\build"
New-Item -ItemType Directory -Force -Path $distDir, $buildStage | Out-Null

$backendExe = Join-Path $buildStage "ThesisLoomBackend.exe"
Write-Host "[build] compiling embedded Go backend ($backendExe)..."
& $goExe build -trimpath -ldflags "-s -w -H=windowsgui" -o $backendExe ./cmd/thesisloom-backend
if ($LASTEXITCODE -ne 0) { throw "go build ThesisLoomBackend.exe failed" }

$wvDir = Join-Path $repoRoot "launcher\webview2"
$coreDll = Join-Path $wvDir "Microsoft.Web.WebView2.Core.dll"
$wfDll = Join-Path $wvDir "Microsoft.Web.WebView2.WinForms.dll"
$loaderDll = Join-Path $wvDir "WebView2Loader.dll"
foreach ($dep in @($coreDll, $wfDll, $loaderDll)) {
  if (-not (Test-Path $dep)) { throw "Missing WebView2 binary: $dep" }
}

$csc = Join-Path $env:WINDIR "Microsoft.NET\Framework64\v4.0.30319\csc.exe"
if (-not (Test-Path $csc)) { $csc = Join-Path $env:WINDIR "Microsoft.NET\Framework\v4.0.30319\csc.exe" }
if (-not (Test-Path $csc)) { throw "csc.exe (.NET Framework 4) not found" }

$singleExe = Join-Path $distDir "ThesisLoom.exe"
$iconPath = Join-Path $repoRoot "Thesisloom.ico"
Write-Host "[build] compiling single-file WebView2 app ($singleExe)..."
& $csc /nologo /target:winexe /platform:x64 /optimize+ `
  "/out:$singleExe" `
  "/win32icon:$iconPath" `
  "/resource:$backendExe,ThesisLoomBackend.exe" `
  "/resource:$coreDll,Microsoft.Web.WebView2.Core.dll" `
  "/resource:$wfDll,Microsoft.Web.WebView2.WinForms.dll" `
  "/resource:$loaderDll,WebView2Loader.dll" `
  /r:System.Windows.Forms.dll /r:System.Drawing.dll /r:System.Net.Http.dll `
  "/r:$coreDll" "/r:$wfDll" `
  (Join-Path $repoRoot "launcher\Program.cs") `
  (Join-Path $repoRoot "launcher\ShellForm.cs")
if ($LASTEXITCODE -ne 0) { throw "csc compilation failed (exit $LASTEXITCODE)" }

if ($WithCLI) {
  $cliExe = Join-Path $distDir "ThesisLoomCLI.exe"
  Write-Host "[build] compiling CLI runner ($cliExe)..."
  & $goExe build -trimpath -ldflags "-s -w" -o $cliExe ./cmd/thesisloom
  if ($LASTEXITCODE -ne 0) { throw "go build ThesisLoomCLI.exe failed" }
} else {
  Remove-Item (Join-Path $distDir "ThesisLoomBackend.exe") -Force -ErrorAction SilentlyContinue
}

$tauriBinDir = Join-Path $repoRoot "desktop_ui\src-tauri\bin"
if (Test-Path (Join-Path $repoRoot "desktop_ui\src-tauri")) {
  New-Item -ItemType Directory -Force -Path $tauriBinDir | Out-Null
  Copy-Item $backendExe (Join-Path $tauriBinDir "ThesisLoomBackend-x86_64-pc-windows-msvc.exe") -Force
}

Get-ChildItem $distDir -Filter "*.exe" | Select-Object Name, Length, LastWriteTime
