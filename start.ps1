# Starts the offline application with one command.
#
#   powershell -ExecutionPolicy Bypass -File app/start.ps1
#
# The server prints the two local addresses for the demonstration window and
# the live recognition window.
param(
  [string]$Addr = "127.0.0.1:8080",
  [switch]$OpenBrowser
)

$ErrorActionPreference = "Stop"
$app = Split-Path -Parent $MyInvocation.MyCommand.Path
$dist = Join-Path $app "dist"
$exe = Join-Path $dist "tomato-server.exe"

if (-not (Test-Path $exe)) {
  Write-Host "未找到 $exe ，请先运行 build.ps1" -ForegroundColor Red
  exit 1
}

Write-Host "番茄叶片健康识别 正在启动 …" -ForegroundColor Cyan
Write-Host "演示窗口  http://$Addr/demo"
Write-Host "实时识别  http://$Addr/live"
Write-Host ""

if ($OpenBrowser) {
  Start-Process "http://$Addr/demo"
  Start-Sleep -Milliseconds 800
  Start-Process "http://$Addr/live"
}

& $exe -addr $Addr -root (Join-Path $dist "runtime") -web (Join-Path $dist "web") -dll (Join-Path $dist "onnxruntime.dll")
