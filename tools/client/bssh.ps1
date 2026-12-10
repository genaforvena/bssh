# bssh from Windows (PowerShell, Windows Terminal): runs the real bssh on the host that holds your
# networks, so it is always the current version. Needs the OpenSSH client that ships with Windows.
# The host is the ssh name in $env:BSSH_HOST, or the first line of ~\.config\bssh\host.
$hostName = $env:BSSH_HOST
if (-not $hostName) {
    $file = Join-Path $HOME '.config\bssh\host'
    if (Test-Path $file) { $hostName = (Get-Content $file -TotalCount 1).Trim() }
}
if (-not $hostName) {
    Write-Error 'bssh: say which host holds your networks: put its ssh name in ~\.config\bssh\host (or set BSSH_HOST)'
    exit 2
}
$remote = if ($env:BSSH_REMOTE_BIN) { $env:BSSH_REMOTE_BIN } else { '~/.local/bin/bssh' }
$cmd = $remote
foreach ($a in $args) { $cmd += " '" + ($a -replace "'", "'\''") + "'" }
$flag = if ([Console]::IsInputRedirected -or [Console]::IsOutputRedirected) { '-T' } else { '-t' }
& ssh $flag $hostName $cmd
exit $LASTEXITCODE
