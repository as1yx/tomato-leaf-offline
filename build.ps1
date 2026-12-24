# Builds the offline release into app/dist.
#
#   powershell -ExecutionPolicy Bypass -File app/build.ps1
#
# The release contains the Go server, the built frontend, the ONNX Runtime
# DLLs and the runtime assets (models, samples, recorded reference values).
param(
  [switch]$SkipWeb,
  [switch]$SkipGo,
  [switch]$SkipKnowledge,
  [string]$KnowledgeSource = "D:\K230D-codex",
  [string]$Package = "D:\frontss\pkg",
  [string]$Vendor = "D:\frontss\vendor\ort-official"
)

$ErrorActionPreference = "Stop"
$app = Split-Path -Parent $MyInvocation.MyCommand.Path
$server = Join-Path $app "server"
$web = Join-Path $app "web"
$dist = Join-Path $app "dist"
$runtime = Join-Path $dist "runtime"

function Step($text) { Write-Host "==> $text" -ForegroundColor Cyan }

if (-not (Test-Path $dist)) { New-Item -ItemType Directory -Force -Path $dist | Out-Null }
if (-not (Test-Path $runtime)) { New-Item -ItemType Directory -Force -Path $runtime | Out-Null }

if (-not $SkipWeb) {
  Step "安装并构建前端"
  Push-Location $web
  try {
    if (Test-Path (Join-Path $web "package-lock.json")) {
      & npm ci --no-audit --no-fund
    } else {
      & npm install --no-audit --no-fund
    }
    if ($LASTEXITCODE -ne 0) { throw "npm install 失败" }
    & npm run build
    if ($LASTEXITCODE -ne 0) { throw "前端构建失败" }
  } finally { Pop-Location }

  Step "复制前端构建产物"
  $webDist = Join-Path $web "dist"
  $target = Join-Path $dist "web"
  if (Test-Path $target) { Remove-Item -Recurse -Force $target }
  Copy-Item -Recurse -Force $webDist $target
}

if (-not $SkipKnowledge) {
  Step "构建知识库索引"
  Push-Location $server
  try {
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    $indexOut = Join-Path $app "runtime\knowledge\index.json"
    $extra = Join-Path $app "docs\项目全过程会话记录.md"
    $arguments = @("./cmd/knowledge", "-src", $KnowledgeSource, "-out", $indexOut)
    if (Test-Path $extra) { $arguments += @("-extra", $extra) }
    & go run @arguments
    if ($LASTEXITCODE -ne 0) {
      Write-Host "  知识库索引构建失败，沿用已有索引" -ForegroundColor Yellow
    }
  } finally { Pop-Location }
}

if (-not $SkipGo) {
  Step "编译 Go 服务端 (GOARCH=amd64)"
  Push-Location $server
  try {
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    & go build -trimpath -o (Join-Path $dist "tomato-server.exe") ./cmd/tomato-server
    if ($LASTEXITCODE -ne 0) { throw "Go 构建失败" }
  } finally { Pop-Location }
}

Step "复制 ONNX Runtime 运行时"
Copy-Item -Force (Join-Path $Vendor "onnxruntime.dll") (Join-Path $dist "onnxruntime.dll")
Copy-Item -Force (Join-Path $Vendor "onnxruntime_providers_shared.dll") (Join-Path $dist "onnxruntime_providers_shared.dll")
Copy-Item -Force (Join-Path $Vendor "onnxruntime.lib") (Join-Path $dist "onnxruntime.lib")
Copy-Item -Force (Join-Path $Vendor "onnxruntime_c_api.h") (Join-Path $dist "onnxruntime_c_api.h")
Copy-Item -Force (Join-Path $Vendor "LICENSE") (Join-Path $dist "ORT_LICENSE")

Step "复制运行资源"
Copy-Item -Recurse -Force (Join-Path $Package "models") (Join-Path $runtime "models")
Copy-Item -Recurse -Force (Join-Path $Package "samples") (Join-Path $runtime "samples")
$refTarget = Join-Path $runtime "reference"
New-Item -ItemType Directory -Force -Path $refTarget | Out-Null
Copy-Item -Force (Join-Path $Package "reference\verified.jsonl") (Join-Path $refTarget "verified.jsonl")
Copy-Item -Recurse -Force (Join-Path $Package "reference\tensors") (Join-Path $refTarget "tensors")
Copy-Item -Force (Join-Path $Package "reference\k230_direct_mirror.py") (Join-Path $refTarget "k230_direct_mirror.py")
Copy-Item -Force (Join-Path $Package "manifest.json") (Join-Path $runtime "manifest.json")

Step "复制知识库索引"
$knowledgeSource = Join-Path $app "runtime\knowledge"
if (Test-Path $knowledgeSource) {
  Copy-Item -Recurse -Force $knowledgeSource (Join-Path $runtime "knowledge")
} else {
  Write-Host "  未找到 runtime\knowledge，跳过" -ForegroundColor Yellow
}

Step "完成"
Get-ChildItem $dist | ForEach-Object {
  if ($_.PSIsContainer) {
    Write-Host ("  {0,-34} <dir>" -f $_.Name)
  } else {
    Write-Host ("  {0,-34} {1,12:N0} bytes" -f $_.Name, $_.Length)
  }
}
Write-Host ""
Write-Host "启动命令:  powershell -ExecutionPolicy Bypass -File app/start.ps1" -ForegroundColor Green
