
$ErrorActionPreference = 'Continue'
$base = 'http://127.0.0.1:8080'
$samples = 'D:\frontss\app\dist\runtime\samples'

function Post-Infer($label, $filePath, $form, $headers) {
  Write-Output ("--- POST /api/v1/infer [{0}]" -f $label)
  try {
    $r = Invoke-WebRequest -Uri "$base/api/v1/infer" -Method Post -Form $form -Headers $headers -UseBasicParsing
    Write-Output ("HTTP {0}" -f $r.StatusCode)
    Write-Output $r.Content
  } catch {
    $resp = $_.Exception.Response
    if ($resp) {
      Write-Output ("HTTP {0}" -f [int]$resp.StatusCode)
      $sr = New-Object System.IO.StreamReader($resp.GetResponseStream())
      Write-Output $sr.ReadToEnd()
      $sr.Close()
    } else { Write-Output ("ERR: " + $_.Exception.Message) }
  }
  Write-Output ''
}

Post-Infer 'healthy.jpg' $null @{ requestId='t-healthy'; target='pc'; file = Get-Item "$samples\healthy.jpg" } @{}
Post-Infer 'wilt.png'   $null @{ requestId='t-wilt';   target='pc'; file = Get-Item "$samples\wilt.png" } @{}
Post-Infer 'lesion.jpg' $null @{ requestId='t-lesion'; target='pc'; file = Get-Item "$samples\lesion.jpg" } @{}
