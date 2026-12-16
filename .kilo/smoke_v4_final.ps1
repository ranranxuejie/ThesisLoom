$ErrorActionPreference = "Stop"
$base = "http://127.0.0.1:18765"
$proj = "v4_smoke"
function Post($path, $obj) {
  $json = $obj | ConvertTo-Json -Depth 8 -Compress
  return Invoke-RestMethod -Uri "$base$path" -Method Post -ContentType "application/json; charset=utf-8" -Body ([System.Text.Encoding]::UTF8.GetBytes($json))
}
function GetApi($path) { return Invoke-RestMethod -Uri "$base$path" }
$src = Get-Content "D:\2026\ThesisLoom\projects\paper_e2e_01\inputs\inputs.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$msg = "只做两件事：1) 把第 6 章结论写完（只复述已有结果，不引入新数字）；2) 用一段话总结当前初稿状态：哪些章节已成稿、哪些还缺什么、下一步建议。"
$chat = @{ project = $proj; message = $msg; runtime = @{ model = $src.model; worker_model = $src.worker_model; base_url = $src.base_url; model_api_key = $src.model_api_key; model_provider = "base_url" } }
Post "/api/v3/chat" $chat | Out-Null
"turn3 started $(Get-Date -Format 'HH:mm:ss')"
$deadline = (Get-Date).AddMinutes(8)
while ((Get-Date) -lt $deadline) {
  Start-Sleep -Seconds 10
  try { $ws = GetApi "/api/v3/workspace?project=$proj" } catch { continue }
  $doc = GetApi "/api/v4/document?project=$proj"
  Write-Output ("running={0} words={1}" -f $ws.running, $doc.stats.words)
  if (-not $ws.running) { break }
}
$ws = GetApi "/api/v3/workspace?project=$proj"
"---SECTIONS---"
foreach ($s in $ws.blackboard.sections) { "{0,-14} {1,6}字 {2}" -f $s.id, $s.word_count, $s.status }
"---ASSISTANT---"
($ws.blackboard.chat_history | Where-Object { $_.role -eq "assistant" } | Select-Object -Last 1).content
