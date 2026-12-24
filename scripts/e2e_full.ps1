
$ErrorActionPreference='Continue'
$base='http://127.0.0.1:8080'
$s='D:/frontss/app/dist/runtime/samples'
function J($u){ try { (Invoke-WebRequest -Uri $u -UseBasicParsing).Content | ConvertFrom-Json } catch { $null } }
function Code($u,$m='GET',$f=$null,$h=$null){
  try {
    if ($f) { $r = Invoke-WebRequest -Uri $u -Method $m -Form $f -Headers $h -UseBasicParsing -ErrorAction Stop }
    else { $r = Invoke-WebRequest -Uri $u -Method $m -Headers $h -UseBasicParsing -ErrorAction Stop }
    return [int]$r.StatusCode
  } catch {
    if ($_.Exception.Response) { return [int]$_.Exception.Response.StatusCode }
    return 0
  }
}
Write-Output '================ 端到端验收 ================'
Write-Output ''
Write-Output '[A] 静态与接口可达'
foreach ($p in @('/demo','/live','/','/api/v1/samples','/api/v1/status','/api/v1/config','/api/v1/k230/ports','/api/v1/samples/healthy/crop.png','/api/v1/samples/healthy/image')) {
  Write-Output ("  {0,-40} HTTP {1}" -f $p, (Code "$base$p"))
}
Write-Output ''
Write-Output '[B] 三张样例真实推理 (ONNX Runtime, 自解码)'
foreach ($f in @('healthy.jpg','wilt.png','lesion.jpg')) {
  $r = Invoke-WebRequest -Uri "$base/api/v1/infer" -Method Post -Form @{ requestId="acc-$f"; target='pc'; file=Get-Item "$s/$f" } -UseBasicParsing
  $j = $r.Content | ConvertFrom-Json
  Write-Output ("  {0,-12} label={1,-8} p={2}  lesion={3}  elapsed={4}ms  sha={5}" -f $f,$j.label,$j.unhealthy,$j.lesion,$j.elapsedMs,$j.inputSha256.Substring(0,12))
}
Write-Output ''
Write-Output '[C] 错误路径'
$cases = @(
  @{n='坏图(非图片)';      u="$base/api/v1/infer"; f=@{requestId='x1';target='pc';file=Get-Item 'D:/frontss/app/scripts/_tmp/bad.txt'}},
  @{n='超限 11MiB';        u="$base/api/v1/infer"; f=@{requestId='x2';target='pc';file=Get-Item 'D:/frontss/app/scripts/_tmp/big.jpg'}},
  @{n='target=k230';       u="$base/api/v1/infer"; f=@{requestId='x3';target='k230';file=Get-Item "$s/healthy.jpg"}},
  @{n='缺文件';            u="$base/api/v1/infer"; f=@{requestId='x4';target='pc'}},
  @{n='任意文件路径';      u="$base/api/v1/infer"; f=@{requestId='x5';target='pc';path='C:/Windows/win.ini'}},
  @{n='跨域 Origin';       u="$base/api/v1/infer"; f=@{requestId='x6';target='pc';file=Get-Item "$s/healthy.jpg"}; h=@{Origin='http://evil.example'}},
  @{n='同源 Origin';       u="$base/api/v1/infer"; f=@{requestId='x7';target='pc';file=Get-Item "$s/healthy.jpg"}; h=@{Origin='http://127.0.0.1:8080'}},
  @{n='任意串口命令';      u="$base/api/v1/k230/connect"; f=@{command='reboot'}},
  @{n='未知样例编号';      u="$base/api/v1/samples/nope/image"; f=$null},
  @{n='未连接取流';        u="$base/api/v1/k230/stream"; f=$null}
)
foreach ($c in $cases) {
  $h = $null; if ($c.h) { $h = $c.h }
  Write-Output ("  {0,-18} HTTP {1}" -f $c.n, (Code $c.u 'POST' $c.f $h))
}
Write-Output ''
Write-Output '[D] 状态字段'
$st = J "$base/api/v1/status"
Write-Output ("  board.imageWritten = {0}   board.versionVerified = {1}" -f $st.board.imageWritten, $st.board.versionVerified)
Write-Output ("  runtime = {0} {1} api=v{2} dll={3}" -f $st.pc.runtime.version,$st.pc.runtime.available,$st.pc.runtime.apiVersion,$st.pc.runtime.dllSha256.Substring(0,16))
Write-Output ("  serial.state = {0} connected = {1}" -f $st.serial.state, $st.serial.connected)
$dc = Invoke-WebRequest -Uri "$base/api/v1/k230/disconnect" -Method Post -UseBasicParsing
Write-Output ("  disconnect -> {0}" -f $dc.Content)
