# modeswitch installer for Windows:
#   irm https://raw.githubusercontent.com/ozkurtomer/modeswitch/main/scripts/install.ps1 | iex
$ErrorActionPreference = 'Stop'

$repo = 'ozkurtomer/modeswitch'
$arch = if ([Environment]::Is64BitOperatingSystem) {
    if ($env:PROCESSOR_ARCHITECTURE -eq 'ARM64') { 'arm64' } else { 'amd64' }
} else { throw 'modeswitch needs a 64-bit Windows.' }

$dir = Join-Path $env:LOCALAPPDATA 'Programs\modeswitch'
New-Item -ItemType Directory -Force -Path $dir | Out-Null

$url = "https://github.com/$repo/releases/latest/download/modeswitch_windows_$arch.zip"
$zip = Join-Path $env:TEMP 'modeswitch.zip'
Write-Host "-> Downloading $url"
Invoke-WebRequest -Uri $url -OutFile $zip -UseBasicParsing
Expand-Archive -Path $zip -DestinationPath $dir -Force
Remove-Item $zip

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $dir) {
    [Environment]::SetEnvironmentVariable('Path', "$userPath;$dir", 'User')
    $env:Path += ";$dir"
    Write-Host "-> Added $dir to your PATH (restart your terminal)"
}

& (Join-Path $dir 'modeswitch.exe') --version
Write-Host 'Next: modeswitch init'
