[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidatePattern('^v[0-9]+\.[0-9]+\.[0-9]+(?:[-+][0-9A-Za-z.-]+)?$')]
    [string]$Tag,

    [string]$Title = "",

    [string]$NotesFile = "",

    [switch]$Prerelease,
    [switch]$Draft,
    [switch]$UseExistingFrontend,
    [switch]$SkipBuild,
    [switch]$SkipSmoke,
    [switch]$DryRun,
    [switch]$AllowDirtySource
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$script:RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..\..")).Path
Set-Location $script:RepoRoot

function Write-Step([string]$Message) {
    Write-Host "[release] $Message" -ForegroundColor Cyan
}

function Write-Ok([string]$Message) {
    Write-Host "[release] $Message" -ForegroundColor Green
}

function Fail([string]$Message) {
    throw "[release] $Message"
}

function Get-CommandPath([string]$Name) {
    $cmd = Get-Command $Name -ErrorAction SilentlyContinue
    if (-not $cmd) {
        Fail "Required command not found: $Name"
    }
    return $cmd.Source
}

if ([string]::IsNullOrWhiteSpace($Title)) {
    $Title = "ThesisLoom $Tag"
}

$notesPath = ""
if (-not [string]::IsNullOrWhiteSpace($NotesFile)) {
    $candidate = $NotesFile
    if (-not [System.IO.Path]::IsPathRooted($candidate)) {
        $candidate = Join-Path $script:RepoRoot $candidate
    }
    if (-not (Test-Path -LiteralPath $candidate -PathType Leaf)) {
        Fail "Release notes file not found: $candidate"
    }
    $notesPath = (Resolve-Path -LiteralPath $candidate).Path
}

$git = Get-CommandPath "git"
$origin = (& $git remote get-url origin 2>$null | Out-String).Trim()
if ($LASTEXITCODE -ne 0 -or $origin -notmatch "github\.com") {
    Fail "git remote 'origin' must point to GitHub."
}

if (-not $SkipBuild) {
    $npmCmd = Get-Command "npm.cmd" -ErrorAction SilentlyContinue
    if (-not $npmCmd) {
        $npmCmd = Get-Command "npm" -ErrorAction SilentlyContinue
    }
    if (-not $npmCmd) {
        Fail "Required command not found: npm"
    }
    $npm = $npmCmd.Source

    $go = Get-Command "go" -ErrorAction SilentlyContinue
    if (-not $go) {
        Fail "Required command not found: go"
    }

    $sourcePaths = @(
        "desktop_ui/src",
        "desktop_ui/public",
        "desktop_ui/index.html",
        "desktop_ui/package.json",
        "desktop_ui/package-lock.json",
        "desktop_ui/vite.config.ts",
        "desktop_ui/tsconfig.json",
        "desktop_ui/scripts",
        "cmd",
        "internal",
        "launcher/Program.cs",
        "launcher/ShellForm.cs",
        "launcher/webview2",
        "scripts/build_go_exe.ps1",
        "assets.go",
        "go.mod",
        "go.sum",
        "Thesisloom.ico"
    )

    $dirtySource = @(& $git status --porcelain --untracked-files=all -- @sourcePaths 2>$null)
    if ($LASTEXITCODE -ne 0) {
        Fail "Could not inspect git status."
    }
    if ($dirtySource.Count -gt 0) {
        if (-not $AllowDirtySource) {
            Write-Host ($dirtySource -join "`n")
            Fail "Build inputs are dirty. Commit or stash them, or pass -AllowDirtySource."
        }
        Write-Warning "Building from a dirty source tree because -AllowDirtySource was supplied."
    }
}

if ($SkipBuild -and $UseExistingFrontend) {
    Write-Warning "-SkipBuild is set; -UseExistingFrontend is ignored."
}

if (-not $SkipBuild) {
    $nodeModules = Join-Path $script:RepoRoot "desktop_ui\node_modules"
    if (-not (Test-Path -LiteralPath $nodeModules -PathType Container)) {
        Write-Step "desktop_ui/node_modules is missing; running npm ci"
        Push-Location (Join-Path $script:RepoRoot "desktop_ui")
        try {
            & $npm ci
            if ($LASTEXITCODE -ne 0) {
                Fail "npm ci failed with exit code $LASTEXITCODE"
            }
        }
        finally {
            Pop-Location
        }
    }

    if ($UseExistingFrontend) {
        $distIndex = Join-Path $script:RepoRoot "desktop_ui\dist\index.html"
        if (-not (Test-Path -LiteralPath $distIndex -PathType Leaf)) {
            Fail "desktop_ui/dist/index.html not found. Build the frontend first or omit -UseExistingFrontend."
        }
        Write-Step "Building the single-file EXE from the existing desktop_ui/dist"
        & (Join-Path $script:RepoRoot "scripts\build_go_exe.ps1") -SkipUI
    }
    else {
        Write-Step "Building the frontend and single-file EXE"
        & (Join-Path $script:RepoRoot "scripts\build_go_exe.ps1")
    }
}
else {
    Write-Step "Reusing dist/ThesisLoom.exe because -SkipBuild was supplied"
}

$exePath = Join-Path $script:RepoRoot "dist\ThesisLoom.exe"
if (-not (Test-Path -LiteralPath $exePath -PathType Leaf)) {
    Fail "Expected artifact not found: $exePath"
}

$exeInfo = Get-Item -LiteralPath $exePath
$sha256 = (Get-FileHash -LiteralPath $exePath -Algorithm SHA256).Hash.ToLowerInvariant()
Write-Step "Artifact: $($exeInfo.FullName)"
Write-Step "Size: $($exeInfo.Length) bytes"
Write-Step "SHA-256: $sha256"

if (-not $SkipSmoke) {
    Write-Step "Running --smoke-check in an isolated temporary workspace"
    $smokeWorkspace = Join-Path $env:TEMP ("ThesisLoom-release-smoke-" + [guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Force -Path $smokeWorkspace | Out-Null
    $stdoutPath = Join-Path $smokeWorkspace "smoke.stdout.txt"
    $stderrPath = Join-Path $smokeWorkspace "smoke.stderr.txt"
    $oldWorkspace = [Environment]::GetEnvironmentVariable("THESISLOOM_WORKSPACE_ROOT", "Process")
    $oldHeadless = [Environment]::GetEnvironmentVariable("THESISLOOM_SMOKE_HEADLESS", "Process")

    try {
        $env:THESISLOOM_WORKSPACE_ROOT = $smokeWorkspace
        $env:THESISLOOM_SMOKE_HEADLESS = "1"

        $proc = Start-Process -FilePath $exePath `
            -ArgumentList "--smoke-check" `
            -WorkingDirectory $script:RepoRoot `
            -WindowStyle Hidden `
            -Wait `
            -PassThru `
            -RedirectStandardOutput $stdoutPath `
            -RedirectStandardError $stderrPath

        $smokeOut = ""
        $smokeErr = ""
        if (Test-Path -LiteralPath $stdoutPath) {
            $smokeOut = [string](Get-Content -LiteralPath $stdoutPath -Raw -ErrorAction SilentlyContinue)
        }
        if (Test-Path -LiteralPath $stderrPath) {
            $smokeErr = [string](Get-Content -LiteralPath $stderrPath -Raw -ErrorAction SilentlyContinue)
        }

        if ($proc.ExitCode -ne 0 -or $smokeOut -notmatch '"ok"\s*:\s*true') {
            Fail "Smoke check failed (exit $($proc.ExitCode)). stdout: $smokeOut stderr: $smokeErr"
        }
        Write-Ok "Smoke check passed"
    }
    finally {
        if ($null -eq $oldWorkspace) {
            Remove-Item Env:THESISLOOM_WORKSPACE_ROOT -ErrorAction SilentlyContinue
        }
        else {
            $env:THESISLOOM_WORKSPACE_ROOT = $oldWorkspace
        }
        if ($null -eq $oldHeadless) {
            Remove-Item Env:THESISLOOM_SMOKE_HEADLESS -ErrorAction SilentlyContinue
        }
        else {
            $env:THESISLOOM_SMOKE_HEADLESS = $oldHeadless
        }
        Remove-Item -LiteralPath $smokeWorkspace -Recurse -Force -ErrorAction SilentlyContinue
    }
}
else {
    Write-Warning "Smoke check skipped because -SkipSmoke was supplied."
}

if ($DryRun) {
    Write-Ok "Dry run complete. No GitHub Release was created or modified."
    exit 0
}

if (-not $env:GH_TOKEN) {
    $userToken = [Environment]::GetEnvironmentVariable("GH_TOKEN", "User")
    if ($userToken) {
        $env:GH_TOKEN = $userToken
    }
}
if (-not $env:GH_TOKEN) {
    Fail "GH_TOKEN is not set. Set a GitHub token with 'repo' scope in the environment."
}
$env:GH_PROMPT_DISABLED = "1"

$gh = Get-CommandPath "gh"
$previousEap = $ErrorActionPreference
$ErrorActionPreference = "Continue"
& $gh auth status *> $null
$authExit = $LASTEXITCODE
$ErrorActionPreference = $previousEap
if ($authExit -ne 0) {
    Fail "GitHub CLI is not authenticated. Run 'gh auth login' or set GH_TOKEN."
}

$previousEap = $ErrorActionPreference
$ErrorActionPreference = "Continue"
& $gh release view $Tag --json tagName *> $null
$releaseExists = ($LASTEXITCODE -eq 0)
$ErrorActionPreference = $previousEap

if ($releaseExists) {
    Write-Step "Release $Tag already exists; replacing $([System.IO.Path]::GetFileName($exePath))"
    & $gh release upload $Tag $exePath --clobber
    if ($LASTEXITCODE -ne 0) {
        Fail "gh release upload failed with exit code $LASTEXITCODE"
    }
}
else {
    $commit = (& $git rev-parse HEAD | Out-String).Trim()
    $ghArgs = @(
        "release", "create", $Tag, $exePath,
        "--title", $Title,
        "--target", $commit
    )
    if ($notesPath) {
        $ghArgs += @("--notes-file", $notesPath)
    }
    else {
        $ghArgs += "--generate-notes"
    }
    if ($Prerelease) {
        $ghArgs += "--prerelease"
    }
    if ($Draft) {
        $ghArgs += "--draft"
    }

    Write-Step "Creating GitHub Release $Tag from $commit"
    & $gh @ghArgs
    if ($LASTEXITCODE -ne 0) {
        Fail "gh release create failed with exit code $LASTEXITCODE"
    }
}

$releaseJson = & $gh release view $Tag --json tagName,url,assets,isDraft,isPrerelease,publishedAt
if ($LASTEXITCODE -ne 0) {
    Fail "Could not read the Release after publishing."
}
$release = $releaseJson | ConvertFrom-Json
$asset = @($release.assets | Where-Object { $_.name -eq "ThesisLoom.exe" }) | Select-Object -First 1
if (-not $asset) {
    Fail "Release $Tag does not contain ThesisLoom.exe after publishing."
}
if ([int64]$asset.size -ne [int64]$exeInfo.Length) {
    Fail "Uploaded asset size mismatch: local=$($exeInfo.Length), remote=$($asset.size)"
}

Write-Ok "Release asset verified: $($asset.name) ($($asset.size) bytes)"
Write-Ok "Release URL: $($release.url)"
Write-Ok "SHA-256: $sha256"
