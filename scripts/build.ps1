# Full TinyType production build:
#   1. verify gofmt
#   2. verify/build the TinyASR native library and model files
#   3. run Go tests
#   4. build frontend + Wails TinyType.exe (production)
#   5. copy external models + licenses next to TinyType.exe
#
# Usage:  pwsh -File scripts/build.ps1 [-SkipTests]
param(
    [switch]$SkipTests
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

Write-Host "==> 1/5 gofmt"
$unformatted = & gofmt -l app.go app_test.go main.go backend
if ($LASTEXITCODE -ne 0) { throw "gofmt gagal" }
if ($unformatted) { throw "File Go belum diformat: $($unformatted -join ', ')" }

Write-Host "==> 2/5 TinyASR native library + models"
$lib = Join-Path $root "third_party/tinyasr/prebuilt/windows-x64/libtinyasr.a"
if (-not (Test-Path $lib)) { & (Join-Path $PSScriptRoot "build-tinyasr.ps1") }
if (-not (Test-Path (Join-Path $root "models/id-ms.tzf"))) { & (Join-Path $PSScriptRoot "fetch-models.ps1") }
if (-not (Test-Path (Join-Path $root "models/silero_vad.onnx"))) { throw "models/silero_vad.onnx tidak ditemukan" }

if (-not $SkipTests) {
    Write-Host "==> 3/5 go test ./..."
    & go test ./... -timeout 300s
    if ($LASTEXITCODE -ne 0) { throw "Go test gagal" }

    Write-Host "==> 3b/5 npm test (frontend)"
    Push-Location (Join-Path $root "frontend")
    try {
        if (-not (Test-Path "node_modules")) {
            & npm ci --no-fund --no-audit
            if ($LASTEXITCODE -ne 0) { throw "npm ci gagal" }
        }
        & npm test
        if ($LASTEXITCODE -ne 0) { throw "Frontend test gagal" }
    } finally {
        Pop-Location
    }
} else {
    Write-Host "==> 3/5 test dilewati (-SkipTests)"
}

Write-Host "==> 4/5 wails build (frontend production + TinyType.exe)"
& wails build -clean -platform windows/amd64 -o TinyType.exe
if ($LASTEXITCODE -ne 0) { throw "Wails build gagal" }

Write-Host "==> 5/5 menyalin model eksternal dan lisensi"
$bin = Join-Path $root "build/bin"
$binModels = Join-Path $bin "models"
New-Item -ItemType Directory -Force -Path $binModels | Out-Null
Copy-Item (Join-Path $root "models/id-ms.tzf"), (Join-Path $root "models/silero_vad.onnx"), (Join-Path $root "models/tinypar.tpar") $binModels -Force
Copy-Item (Join-Path $root "third_party/tinyasr/LICENSE") (Join-Path $bin "LICENSE-TinyASR.txt") -Force
Copy-Item (Join-Path $root "docs/THIRD_PARTY_NOTICES.md") (Join-Path $bin "THIRD_PARTY_NOTICES.md") -Force
$exe = Get-Item (Join-Path $bin "TinyType.exe")
Write-Host "SELESAI: $($exe.FullName) ($($exe.Length) byte) + models di $binModels"
