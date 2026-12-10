# bssh from your Mac or Windows PC

bssh needs `sshfs` and your network files, so the real program lives on one host (the one you
log in to today). From any other computer you do not install bssh: you install a one-file
launcher that runs the host's bssh over ssh. The program it runs is the host's, so it is always
the current version.

## What you need

- You can already `ssh YOURHOST` from that computer (key login, so no password per command).
- The host has bssh installed. It keeps itself current: the plant installs (the `installed` duty) the newest commit whose
  CI passed (`tools/install.sh`) and publishes it as the GitHub release `latest` (`tools/release.sh`).

## One line per platform

Replace `YOURHOST` with the ssh name of the Linux host that holds your networks.

| Where | Paste this |
|---|---|
| The Linux host itself (full bssh) | `curl -fsSL https://github.com/genaforvena/bssh/releases/latest/download/install.sh \| sh` |
| ... and keep it current daily | `curl -fsSL https://github.com/genaforvena/bssh/releases/latest/download/install.sh \| sh -s -- --auto` |
| A Mac, or another Linux computer (launcher) | `curl -fsSL https://github.com/genaforvena/bssh/releases/latest/download/install.sh \| sh -s -- --client YOURHOST` |
| Windows 10/11, PowerShell | `$env:BSSH_HOST='YOURHOST'; irm https://github.com/genaforvena/bssh/releases/latest/download/install.ps1 \| iex` |

Each checks its download against the release's `SHA256SUMS` and stops if it does not match. Linux and
Mac install into `~/.local/bin` (`BSSH_INSTALL_DIR` moves it; the script tells you if it is not on your PATH); Windows installs
`bssh.cmd` and `bssh.ps1` into `~\bin` and adds it to your PATH, so `bssh` works in a new PowerShell,
Windows Terminal or `cmd` window without changing the script policy. Run the same line again to update.
The Windows installer has so far only been read, not run, so tell me if it stumbles.

## Notes

- Interactive use gets a real terminal (so `bssh home` and full-screen programs work); a pipe or
  redirect gets none, exactly as with `ssh`. The exit status is the command's.
- Your Mac or PC is not a machine in the network unless you add it as a member (a Mac can be, with
  nothing installed on it; Windows machines cannot be members yet). The launcher only gives you the
  network's tree from where you sit.
- Inside `tmux` on the host, run `bssh` as usual: the launcher is for the computer you sit at.
- The launcher reads the host from `BSSH_HOST` or the first line of `~/.config/bssh/host`,
  and runs `~/.local/bin/bssh` on it unless `BSSH_REMOTE_BIN` names another path.
- Release files: Linux binaries (amd64, arm64), the two launchers and `SHA256SUMS`, all from the same
  commit; the release notes name it, and are written only after the files upload, so a commit in the
  notes means the release is complete. If `main` stays more than 6 hours ahead of `latest` (a failing
  install or CI), the release check turns RED instead of quietly serving an old build.
