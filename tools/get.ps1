# One-line installer for Windows, published with each release as install.ps1.
#   $env:BSSH_HOST = 'YOURHOST'; irm https://github.com/genaforvena/bssh/releases/latest/download/install.ps1 | iex
# YOURHOST is the ssh name of the Linux host that holds your networks. Installs a launcher (bssh.cmd +
# bssh.ps1) into ~\bin and puts that on your PATH; the launcher runs the host's bssh over ssh, so it is
# always the current version. Needs the OpenSSH client that ships with Windows 10/11.
$ErrorActionPreference = 'Stop'
$base = if ($env:BSSH_BASE) { $env:BSSH_BASE } else { 'https://github.com/genaforvena/bssh/releases/latest/download' }
if (-not $env:BSSH_HOST) { throw "Set the host first:  `$env:BSSH_HOST = 'YOURHOST'  (the ssh name of the machine that holds your networks)" }
$dir = Join-Path $HOME 'bin'
$cfg = Join-Path $HOME '.config\bssh'
New-Item -ItemType Directory -Force $dir, $cfg | Out-Null
$tmp = Join-Path ([IO.Path]::GetTempPath()) ('bssh-' + [guid]::NewGuid())
New-Item -ItemType Directory $tmp | Out-Null
try {
    foreach ($f in 'SHA256SUMS', 'bssh.ps1') { Invoke-WebRequest "$base/$f" -OutFile (Join-Path $tmp $f) -UseBasicParsing }
    $want = (Get-Content (Join-Path $tmp 'SHA256SUMS') | Where-Object { $_ -match '\sbssh\.ps1$' }) -split '\s+' | Select-Object -First 1
    $got = (Get-FileHash (Join-Path $tmp 'bssh.ps1') -Algorithm SHA256).Hash.ToLower()
    if (-not $want -or $want.ToLower() -ne $got) { throw 'checksum of bssh.ps1 does not match the release' }
    Copy-Item (Join-Path $tmp 'bssh.ps1') (Join-Path $dir 'bssh.ps1') -Force
} finally { Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue }
Set-Content (Join-Path $dir 'bssh.cmd') '@powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0bssh.ps1" %*'
Set-Content (Join-Path $cfg 'host') $env:BSSH_HOST
$path = [Environment]::GetEnvironmentVariable('Path', 'User')
if (-not (($path -split ';') -contains $dir)) { [Environment]::SetEnvironmentVariable('Path', "$path;$dir", 'User') }
Write-Host "installed the bssh launcher in $dir (host: $env:BSSH_HOST). Open a new terminal and type: bssh show home"
