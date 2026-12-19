param(
    [int]$Port = 18765,
    [string]$TunnelName = "thesisloom",
    [switch]$Rebuild
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$ExePath = Join-Path $Root "launcher\build\ThesisLoomPublic.exe"
$Cloudflared = "C:\Program Files (x86)\cloudflared\cloudflared.exe"

if (-not (Test-Path $Cloudflared)) {
    $cmd = Get-Command cloudflared -ErrorAction SilentlyContinue
    if ($cmd) { $Cloudflared = $cmd.Source }
    else { throw "cloudflared.exe not found. Please install cloudflared first." }
}

if ($Rebuild -or -not (Test-Path $ExePath)) {
    Write-Host "[1/3] Building frontend (desktop_ui/dist)..." -ForegroundColor Cyan
    Push-Location (Join-Path $Root "desktop_ui")
    try { & npm.cmd run build } finally { Pop-Location }
    if ($LASTEXITCODE -ne 0) { throw "Frontend build failed." }

    Write-Host "[2/3] Building ThesisLoomPublic.exe..." -ForegroundColor Cyan
    Push-Location $Root
    try { go build -o $ExePath ./cmd/thesisloom } finally { Pop-Location }
    if ($LASTEXITCODE -ne 0) { throw "Go build failed." }
}

# Stop old instances if running so port/tunnel are clean
Get-Process -Name "ThesisLoomPublic" -ErrorAction SilentlyContinue | Stop-Process -Force
Get-Process -Name "cloudflared" -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep -Milliseconds 500

Write-Host "[3/3] Starting ThesisLoom (public mode) & Cloudflare Tunnel..." -ForegroundColor Cyan
$env:THESISLOOM_PUBLIC_MODE = "1"
$serverProc = Start-Process -FilePath $ExePath -ArgumentList "-no-ui", "-port", "$Port" -WorkingDirectory $Root -PassThru -WindowStyle Minimized
$tunnelProc = Start-Process -FilePath $Cloudflared -ArgumentList "tunnel", "--protocol", "http2", "run", $TunnelName -PassThru -WindowStyle Minimized

Start-Sleep -Seconds 3
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
try {
    $resp = Invoke-RestMethod -Uri "https://thesisloom.me/api/auth/me" -TimeoutSec 10
    Write-Host "LIVE: https://thesisloom.me (public_mode=$($resp.public_mode), server PID=$($serverProc.Id), tunnel PID=$($tunnelProc.Id))" -ForegroundColor Green
} catch {
    Write-Host "Started (server PID=$($serverProc.Id), tunnel PID=$($tunnelProc.Id)), waiting for tunnel edge propagation..." -ForegroundColor Yellow
}
