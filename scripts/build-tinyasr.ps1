# Builds the official TinyASR C API static library for Windows x64 with the
# GNU Rust target (the MSVC staticlib cannot be linked by cgo/MinGW).
#
# Usage:  pwsh -File scripts/build-tinyasr.ps1
param(
    [switch]$SkipTargetInstall
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$src = Join-Path $root "third_party/tinyasr"
$dst = Join-Path $root "third_party/tinyasr/prebuilt/windows-x64"
$lib = Join-Path $src "target/x86_64-pc-windows-gnu/release/libtinyasr.a"

if (-not (Test-Path (Join-Path $src "Cargo.toml"))) {
    throw "Sumber TinyASR tidak ditemukan di $src. Lihat docs/TINYASR_INTEGRATION.md untuk clone sparse-checkout."
}

$installed = (& rustup target list --installed) -join "`n"
if ($installed -notmatch "x86_64-pc-windows-gnu") {
    if ($SkipTargetInstall) { throw "Target Rust x86_64-pc-windows-gnu belum terpasang." }
    & rustup target add x86_64-pc-windows-gnu
    if ($LASTEXITCODE -ne 0) { throw "rustup target add gagal" }
}

Push-Location $src
try {
    & cargo build --release --features c-api --target x86_64-pc-windows-gnu
    if ($LASTEXITCODE -ne 0) { throw "cargo build TinyASR gagal (exit $LASTEXITCODE)" }
} finally {
    Pop-Location
}

New-Item -ItemType Directory -Force -Path (Join-Path $dst "include") | Out-Null
Copy-Item $lib (Join-Path $dst "libtinyasr.a") -Force
Copy-Item (Join-Path $src "include/*.h") (Join-Path $dst "include") -Force
Copy-Item (Join-Path $src "LICENSE") (Join-Path $dst "LICENSE") -Force
$size = (Get-Item (Join-Path $dst "libtinyasr.a")).Length
Write-Host "TinyASR native library siap: $dst\libtinyasr.a ($size bytes)"
