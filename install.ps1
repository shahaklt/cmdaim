# cmdaim installer for Windows.
#   irm https://raw.githubusercontent.com/shahaklt/cmdaim/main/install.ps1 | iex
$ErrorActionPreference = 'Stop'
$repo = 'shahaklt/cmdaim'
$arch = if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
$asset = "cmdaim_windows_$arch.zip"
$base = "https://github.com/$repo/releases/latest/download"
$dir = Join-Path $env:LOCALAPPDATA 'cmdaim\bin'
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("cmdaim-" + [guid]::NewGuid())
New-Item -ItemType Directory -Force $tmp, $dir | Out-Null
try {
    Write-Host "  > downloading $asset"
    Invoke-WebRequest "$base/$asset" -OutFile "$tmp\$asset" -UseBasicParsing
    Invoke-WebRequest "$base/checksums.txt" -OutFile "$tmp\checksums.txt" -UseBasicParsing
    $want = (Get-Content "$tmp\checksums.txt" | Where-Object { $_ -match " $([regex]::Escape($asset))$" }) -split ' ' | Select-Object -First 1
    $got = (Get-FileHash "$tmp\$asset" -Algorithm SHA256).Hash.ToLower()
    if (-not $want -or $want -ne $got) { throw 'checksum mismatch, aborting' }
    Expand-Archive "$tmp\$asset" -DestinationPath $tmp -Force
    Copy-Item "$tmp\cmdaim.exe" "$dir\cmdaim.exe" -Force
} finally {
    Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
    [Environment]::SetEnvironmentVariable('Path', "$userPath;$dir", 'User')
    $env:Path += ";$dir"
    Write-Host "  > added $dir to your PATH (new terminals pick it up)"
}
Write-Host "  > installed to $dir\cmdaim.exe"
Write-Host ""
Write-Host "  run:  cmdaim"
