$ErrorActionPreference = 'Stop'
$repo = 'raylison100/tokenscope'
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$url = "https://github.com/$repo/releases/latest/download/tokenscope_windows_$arch.exe"
$tmp = Join-Path $env:TEMP "tokenscope-install-$([guid]::NewGuid()).exe"
Write-Host "Baixando $url"
Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $tmp
try {
    & $tmp install
} finally {
    Remove-Item $tmp -ErrorAction SilentlyContinue
}
