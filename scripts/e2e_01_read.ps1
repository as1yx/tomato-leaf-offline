
$ErrorActionPreference = 'Continue'
$base = 'http://127.0.0.1:8080'
function Show($name, $r) {
  Write-Output ("=== {0} -> HTTP {1}" -f $name, $r.StatusCode)
  $body = $r.Content
  if ($body.Length -gt 4000) { $body = $body.Substring(0,4000) + '...[truncated]' }
  Write-Output $body
  Write-Output ''
}
try { Show 'GET /api/v1/samples' (Invoke-WebRequest -Uri "$base/api/v1/samples" -UseBasicParsing) } catch { Write-Output ("ERR samples: " + $_.Exception.Message) }
try { Show 'GET /api/v1/status' (Invoke-WebRequest -Uri "$base/api/v1/status" -UseBasicParsing) } catch { Write-Output ("ERR status: " + $_.Exception.Message) }
try { Show 'GET /api/v1/config' (Invoke-WebRequest -Uri "$base/api/v1/config" -UseBasicParsing) } catch { Write-Output ("ERR config: " + $_.Exception.Message) }
