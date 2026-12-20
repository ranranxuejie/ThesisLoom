param(
    [string]$Branch = "master",
    [int]$Port = 18765,
    [string]$TunnelName = "thesisloom",
    [string]$Proxy = "",
    [switch]$Force
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$LogFile = Join-Path $Root "deploy_24h.log"
$LockFile = Join-Path $Root "deploy_24h.lock"
$ExePath = Join-Path $Root "launcher\build\ThesisLoomPublic.exe"

function Write-Log([string]$msg) {
    $line = "[$(Get-Date -Format 'yyyy-MM-dd HH:mm:ss')] $msg"
    Add-Content -Path $LogFile -Value $line -Encoding UTF8
    Write-Host $line
}

# Prevent overlapping runs (ignore stale lock older than 15 minutes)
if (Test-Path $LockFile) {
    $age = (Get-Date) - (Get-Item $LockFile).LastWriteTime
    if ($age.TotalMinutes -lt 15) { exit 0 }
    Remove-Item $LockFile -Force -ErrorAction SilentlyContinue
}
Set-Content -Path $LockFile -Value $PID -Encoding ASCII

try {
    Set-Location $Root

    # Optional proxy for git fetch/pull if the 24h PC needs one
    $gitArgs = @("-c", "protocol.version=0", "-c", "http.sslBackend=schannel")
    if ($Proxy) {
        $gitArgs += @("-c", "http.proxy=$Proxy", "-c", "https.proxy=$Proxy")
    }

    $needRebuild = $Force.IsPresent -or (-not (Test-Path $ExePath))
    $prevEAP = $ErrorActionPreference
    $ErrorActionPreference = "Continue"
    & git @gitArgs fetch origin $Branch *> $null
    $fetchExit = $LASTEXITCODE
    $ErrorActionPreference = $prevEAP
    if ($fetchExit -eq 0) {
        $localHead = (& git rev-parse HEAD).Trim()
        $remoteHead = (& git rev-parse "origin/$Branch").Trim()
        if ($localHead -ne $remoteHead) {
            Write-Log "Update detected: $localHead -> $remoteHead. Pulling..."
            $changedFiles = & git diff --name-only $localHead $remoteHead
            $ErrorActionPreference = "Continue"
            # Discard local build artifacts in desktop_ui/dist so git pull never conflicts
            & git checkout -- desktop_ui/dist *> $null
            & git clean -fd desktop_ui/dist *> $null
            & git @gitArgs pull --ff-only origin $Branch *> $null
            $pullExit = $LASTEXITCODE
            $ErrorActionPreference = $prevEAP
            if ($pullExit -ne 0) {
                throw "git pull --ff-only failed (local changes conflict?)"
            }
            $needRebuild = $true
            if ($changedFiles -match "desktop_ui/package-lock\.json") {
                Write-Log "package-lock.json changed, running npm ci..."
                Push-Location (Join-Path $Root "desktop_ui")
                try { & npm.cmd ci } finally { Pop-Location }
            }
        }
    } else {
        Write-Log "Warning: git fetch failed (exit $fetchExit), continuing with process watchdog."
    }

    if ($needRebuild) {
        Write-Log "Building frontend (desktop_ui/dist)..."
        Push-Location (Join-Path $Root "desktop_ui")
        try { & npm.cmd run build } finally { Pop-Location }
        if ($LASTEXITCODE -ne 0) { throw "Frontend build failed" }

        Write-Log "Stopping old ThesisLoomPublic.exe before Go build..."
        Get-Process -Name "ThesisLoomPublic" -ErrorAction SilentlyContinue | Stop-Process -Force
        Start-Sleep -Milliseconds 500

        Write-Log "Building ThesisLoomPublic.exe..."
        New-Item -ItemType Directory -Path (Split-Path $ExePath) -Force | Out-Null
        & go build -o $ExePath ./cmd/thesisloom
        if ($LASTEXITCODE -ne 0) { throw "Go build failed" }
        Write-Log "Build completed."
    }

    # Watchdog 1: ensure ThesisLoomPublic.exe is running in public mode
    if (-not (Get-Process -Name "ThesisLoomPublic" -ErrorAction SilentlyContinue)) {
        $env:THESISLOOM_PUBLIC_MODE = "1"
        $p = Start-Process -FilePath $ExePath -ArgumentList "-no-ui", "-port", "$Port" -WorkingDirectory $Root -PassThru -WindowStyle Hidden
        Write-Log "Started ThesisLoomPublic.exe (PID=$($p.Id), port=$Port, public_mode=1)"
    }

    # Watchdog 2: ensure cloudflared tunnel is running
    if (-not (Get-Process -Name "cloudflared" -ErrorAction SilentlyContinue)) {
        $cf = "C:\Program Files (x86)\cloudflared\cloudflared.exe"
        if (-not (Test-Path $cf)) {
            $cmd = Get-Command cloudflared -ErrorAction SilentlyContinue
            if ($cmd) { $cf = $cmd.Source }
        }
        if ($cf -and (Test-Path $cf)) {
            $tunnelTarget = $TunnelName
            $cfgPath = Join-Path $env:USERPROFILE ".cloudflared\config.yml"
            if (Test-Path $cfgPath) {
                $m = Select-String -Path $cfgPath -Pattern '^\s*tunnel:\s*(\S+)' | Select-Object -First 1
                if ($m -and $m.Matches.Groups[1].Value) {
                    $tunnelTarget = $m.Matches.Groups[1].Value.Trim()
                }
            }
            $t = Start-Process -FilePath $cf -ArgumentList "tunnel", "--protocol", "http2", "run", $tunnelTarget -PassThru -WindowStyle Hidden
            Write-Log "Started cloudflared tunnel '$tunnelTarget' (PID=$($t.Id))"
        } else {
            Write-Log "Warning: cloudflared.exe not found."
        }
    }

    # Trim log file to last 300 lines
    if (Test-Path $LogFile) {
        $lines = Get-Content $LogFile
        if ($lines.Count -gt 300) {
            $lines | Select-Object -Last 300 | Set-Content $LogFile -Encoding UTF8
        }
    }
} catch {
    Write-Log "ERROR: $($_.Exception.Message)"
    exit 1
} finally {
    Remove-Item $LockFile -Force -ErrorAction SilentlyContinue
}
