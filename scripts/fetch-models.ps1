# Downloads the official TinyASR model files needed by TinyType and unpacks
# them into .\models. TinyType.exe can also do this itself on first run.
#
# Usage:  pwsh -File scripts/fetch-models.ps1
param(
    [string]$ModelsDir = ""
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($ModelsDir)) { $ModelsDir = Join-Path $root "models" }
New-Item -ItemType Directory -Force -Path $ModelsDir | Out-Null

$base = "https://huggingface.co/TelegramMessenger/TinyASR/resolve/main/models/"
$files = @(
    @{ Gz = "id-ms.tzf.gz"; Raw = "id-ms.tzf"; Sha256 = "5f4dc3a9a59b4ffbac3dfcef3cbd487c1859cb3967f38c1400e7a85230ae7eac" },
    @{ Gz = "silero_vad.onnx.gz"; Raw = "silero_vad.onnx"; Sha256 = "4f4fd094f7d05a852d037c5c190c91fd2c0b87047f4f788da63ad7322e7fbc13" },
    @{ Gz = "tinypar.tpar.gz"; Raw = "tinypar.tpar"; Sha256 = "cc84c450dd4e4fd84932e09f1e4154cced22ce2026a2e949d26ceeca072a4d50" }
)

foreach ($f in $files) {
    $gz = Join-Path $ModelsDir $f.Gz
    $raw = Join-Path $ModelsDir $f.Raw
    $tmp = "$raw.tmp"

    if (Test-Path $raw) {
        Write-Host "Sudah ada: $($f.Raw)"
        continue
    }
    if (-not (Test-Path $gz)) {
        Write-Host "Mengunduh $($f.Gz)..."
        & curl.exe -L --fail --retry 3 -o $gz ($base + $f.Gz)
        if ($LASTEXITCODE -ne 0) { throw "Unduhan gagal: $($f.Gz)" }
    }
    $hash = (Get-FileHash $gz -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($hash -ne $f.Sha256) { throw "Checksum tidak cocok untuk $($f.Gz): $hash" }

    $in = [System.IO.File]::OpenRead($gz)
    try {
        $gzip = New-Object System.IO.Compression.GZipStream($in, [System.IO.Compression.CompressionMode]::Decompress)
        $out = [System.IO.File]::Create($tmp)
        try { $gzip.CopyTo($out) } finally { $out.Dispose(); $gzip.Dispose() }
    } finally {
        $in.Dispose()
    }
    Move-Item -Force $tmp $raw
    Write-Host "Siap: $($f.Raw) ($((Get-Item $raw).Length) byte)"
}
