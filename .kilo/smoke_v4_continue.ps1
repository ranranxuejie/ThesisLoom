$ErrorActionPreference = "Stop"
$base = "http://127.0.0.1:18765"
$proj = "v4_smoke"
function Post($path, $obj) {
  $json = $obj | ConvertTo-Json -Depth 8 -Compress
  return Invoke-RestMethod -Uri "$base$path" -Method Post -ContentType "application/json; charset=utf-8" -Body ([System.Text.Encoding]::UTF8.GetBytes($json))
}
function GetApi($path) { return Invoke-RestMethod -Uri "$base$path" }

$src = Get-Content "D:\2026\ThesisLoom\projects\paper_e2e_01\inputs\inputs.json" -Raw -Encoding UTF8 | ConvertFrom-Json
$msg = "继续把第 4 章实验、第 5 章讨论、第 6 章结论写完（数字逐字来自材料，图表要引用并给图注），然后给我一份最终回复：哪些已写完、哪些还缺。"
$chat = @{ project = $proj; message = $msg; runtime = @{ model = $src.model; worker_model = $src.worker_model; base_url = $src.base_url; model_api_key = $src.model_api_key; model_provider = "base_url" } }
Post "/api/v3/chat" $chat | Out-Null
"chat2 started $(Get-Date -Format 'HH:mm:ss')"

$deadline = (Get-Date).AddMinutes(9)
while ((Get-Date) -lt $deadline) {
  Start-Sleep -Seconds 12
  try { $ws = GetApi "/api/v3/workspace?project=$proj" } catch { continue }
  $doc = GetApi "/api/v4/document?project=$proj"
  Write-Output ("running={0} blocks={1} words={2}" -f $ws.running, $doc.blocks.Count, $doc.stats.words)
  if (-not $ws.running) { break }
}
$ws = GetApi "/api/v3/workspace?project=$proj"
"---FINAL---"
foreach ($s in $ws.blackboard.sections) {
  $tail = if ($s.content -and $s.content.Length -gt 40) { $s.content.Substring($s.content.Length - 40).Replace("`n", " ") } else { "" }
  "{0,-14} {1,6}字 {2,-9} | ...{3}" -f $s.id, $s.word_count, $s.status, $tail
}
"---ASSISTANT---"
($ws.blackboard.chat_history | Where-Object { $_.role -eq "assistant" } | Select-Object -Last 1).content
