param(
    [string]$TaskName = "ThesisLoom-24h-AutoUpdate",
    [int]$IntervalMinutes = 5,
    [string]$Proxy = ""
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $MyInvocation.MyCommand.Path
$ScriptPath = Join-Path $Root "deploy_24h_server.ps1"

if (-not (Test-Path $ScriptPath)) {
    throw "deploy_24h_server.ps1 not found at $ScriptPath"
}

$arg = "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$ScriptPath`""
if ($Proxy) {
    $arg += " -Proxy `"$Proxy`""
}

$action = New-ScheduledTaskAction -Execute "powershell.exe" -Argument $arg -WorkingDirectory $Root
$triggerRepeat = New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) `
    -RepetitionInterval (New-TimeSpan -Minutes $IntervalMinutes) `
    -RepetitionDuration (New-TimeSpan -Days 3650)
$triggerLogon = New-ScheduledTaskTrigger -AtLogOn
$settings = New-ScheduledTaskSettingsSet `
    -AllowStartIfOnBatteries `
    -DontStopIfGoingOnBatteries `
    -StartWhenAvailable `
    -MultipleInstances IgnoreNew

Register-ScheduledTask `
    -TaskName $TaskName `
    -Action $action `
    -Trigger @($triggerRepeat, $triggerLogon) `
    -Settings $settings `
    -Description "Checks GitHub every $IntervalMinutes minutes, pulls updates, rebuilds, and keeps ThesisLoom + Cloudflare Tunnel alive." `
    -Force | Out-Null

Write-Host "Registered scheduled task '$TaskName' (every $IntervalMinutes min + at logon)." -ForegroundColor Green
Write-Host "Running initial deployment now..." -ForegroundColor Cyan

if ($Proxy) {
    & powershell.exe -NoProfile -ExecutionPolicy Bypass -File $ScriptPath -Force -Proxy $Proxy
} else {
    & powershell.exe -NoProfile -ExecutionPolicy Bypass -File $ScriptPath -Force
}
