# bssh from your Mac or Windows PC

bssh needs `sshfs` and your network files, so the real program lives on one host (the one you
log in to today). From any other computer you do not install bssh: you install a one-file
launcher that runs the host's bssh over ssh. The program it runs is the host's, so it is always
the current version.

## What you need

- You can already `ssh YOURHOST` from that computer (key login, so no password per command).
- The host has bssh installed. It keeps itself current: a timer installs the newest commit whose
  CI passed (`tools/install.sh`) and publishes it as the GitHub release `latest` (`tools/release.sh`).

## Mac or Linux

```console
$ mkdir -p ~/bin ~/.config/bssh
$ curl -L -o ~/bin/bssh https://github.com/genaforvena/bssh/releases/latest/download/bssh-client.sh
$ chmod +x ~/bin/bssh
$ echo YOURHOST > ~/.config/bssh/host        # the ssh name of the host
$ bssh show home                             # works like on the host
```

Make sure `~/bin` is on your PATH (`export PATH=$HOME/bin:$PATH` in `~/.zshrc` or `~/.bash_profile`).

## Windows (PowerShell or Windows Terminal)

The OpenSSH client ships with Windows 10 and 11.

```powershell
mkdir $HOME\bin, $HOME\.config\bssh -Force
Invoke-WebRequest https://github.com/genaforvena/bssh/releases/latest/download/bssh.ps1 -OutFile $HOME\bin\bssh.ps1
Set-Content $HOME\.config\bssh\host YOURHOST
Set-Alias bssh $HOME\bin\bssh.ps1            # put this line in your $PROFILE to keep it
bssh show home
```

If PowerShell refuses to run the script: `Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`.

## Notes

- Interactive use gets a real terminal (so `bssh home` and full-screen programs work); a pipe or
  redirect gets none, exactly as with `ssh`. The exit status is the command's.
- Your Mac or PC is not a machine in the network unless you add it as a member (a Mac can be, with
  nothing installed on it; Windows machines cannot be members yet). The launcher only gives you the
  network's tree from where you sit.
- Inside `tmux` on the host, run `bssh` as usual: the launcher is for the computer you sit at.
- Release files: Linux binaries (amd64, arm64), the two launchers and `SHA256SUMS`, all from the same
  commit; the release notes name it.
