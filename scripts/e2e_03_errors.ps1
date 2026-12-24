
$ErrorActionPreference = 'Continue'
$base = 'http://127.0.0.1:8080'
$tmp = 'D:\frontss\app\scripts\_tmp'
New-Item -ItemType Directory -Force -Path $tmp | Out-Null

function Try-Req($label, $sb) {
  Write-Output ("--- {0}" -f $label)
  try {
    $r = Invoke-WebRequest -Uri $sb.Uri -Method $sb.Method -Form $sb.Form -Headers $sb.Headers -UseBasicParsing -ErrorAction Stop
    Write-Output ("HTTP {0}" -f $r.StatusCode); Write-Output $r.Content
  } catch {
    $resp = $_.Exception.Response
    if ($resp) {
      Write-Output ("HTTP {0}" -f [int]$resp.StatusCode)
      try { $sr = New-Object System.IO.StreamReader($resp.GetResponseStream()); Write-Output $sr.ReadToEnd(); $sr.Close() } catch { Write-Output '(no body)' }
    } else { Write-Output ("ERR: " + $_.Exception.Message) }
  }
  Write-Output ''
}

# 1. 坏图 (not an image)
Set-Content -Path "$tmp\bad.txt" -Value "this is not an image" -Encoding utf8
Try-Req '坏图 -> 期望 400' @{ Uri="$base/api/v1/infer"; Method='Post'; Form=@{ requestId='e1'; target='pc'; file = Get-Item "$tmp\bad.txt" } }

# 2. 超限 (>10 MiB)
$big = New-Object byte[] (11 * 1024 * 1024)
[System.IO.File]::WriteAllBytes("$tmp\big.jpg", $big)
Try-Req '超限 11MiB -> 期望 413' @{ Uri="$base/api/v1/infer"; Method='Post'; Form=@{ requestId='e2'; target='pc'; file = Get-Item "$tmp\big.jpg" } }

# 3. target=k230 -> 期望 409
Try-Req 'target=k230 -> 期望 409' @{ Uri="$base/api/v1/infer"; Method='Post'; Form=@{ requestId='e3'; target='k230'; file = Get-Item 'D:\frontss\app\dist\runtime\samples\healthy.jpg' } }

# 4. 缺文件 -> 期望 400
Try-Req '缺文件 -> 期望 400' @{ Uri="$base/api/v1/infer"; Method='Post'; Form=@{ requestId='e4'; target='pc' } }

# 5. 跨域 Origin -> 期望 403
Try-Req '跨域 Origin -> 期望 403' @{ Uri="$base/api/v1/infer"; Method='Post'; Form=@{ requestId='e5'; target='pc'; file = Get-Item 'D:\frontss\app\dist\runtime\samples\healthy.jpg' }; Headers=@{ Origin='http://evil.example' } }

# 6. 同源 Origin -> 期望 200
Try-Req '同源 Origin -> 期望 200' @{ Uri="$base/api/v1/infer"; Method='Post'; Form=@{ requestId='e6'; target='pc'; file = Get-Item 'D:\frontss\app\dist\runtime\samples\healthy.jpg' }; Headers=@{ Origin='http://127.0.0.1:8080' } }

# 7. 任意路径读取 -> 期望拒绝
Try-Req '任意文件路径 -> 期望 400/404' @{ Uri="$base/api/v1/infer"; Method='Post'; Form=@{ requestId='e7'; target='pc'; path='C:/Windows/win.ini' } }

# 8. 任意串口命令 -> 期望拒绝
Try-Req '任意串口命令 -> 期望 400' @{ Uri="$base/api/v1/k230/connect"; Method='Post'; Form=@{ command='reboot' } }
