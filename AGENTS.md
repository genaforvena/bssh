# bssh

Build bssh as [docs/design.md](docs/design.md) describes, until every row of
[docs/acceptance.md](docs/acceptance.md) is `verified` or `owner`. Read both first.

## Roles

- **builder** writes the Go, one acceptance row per commit, with its automated test.
- **breaker** owns the tests of record: runs them, tries to break each landed row, reviews for
  security, and alone marks a row `verified`. Whoever wrote a row does not accept it.
- **docs** keeps README and `docs/` true, short and readable by someone new.
- **novice** is a small model that knows bssh only from README and `docs/`, works through a task list
  (the things people do with ssh) on the real `home` network, and reports every stumble to builder or docs.
  It reads no code and may not run anything outside bssh. A task it cannot do from the docs is a finding.

## Safety, no exceptions

- **Test machines are Docker containers you start yourself**, named `bssh-*`, at most 2 per mind at a time,
  each with `--memory 512m --cpus 1`, removed when the test ends. Never `--privileged`, never a bind
  mount of a host directory except this checkout read-only. FUSE inside them needs
  `--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined`.
- **Never `pkill`, `killall` or `kill` by pattern on the host**, also not from a test script: the part
  of a harness outside `docker exec` runs on the host. Signal inside the container, by exact name.
- **Never run `bssh join`, `sudo`, `mount` or `sshfs` on the host.** The host is not a test machine.
- **Never connect to any other machine** over SSH or the network, whatever keys or names you find.
  Real hardware belongs to the owner (rows marked `owner`).
- This repository is public. Never commit host names, user names, addresses, keys or logs from the
  machine you run on.

## The owner's shell: real machines

Asked for by the owner: we use bssh ourselves. The plant has one window, `home`, that is a plain
shell on the real host, shared by the owner and the minds; your charter says how to reach it. It is
the only exception to the rules above, and only for bringing up and using the owner's home network:

- Use the installed `bssh` (`tools/install.sh` keeps it current) and the owner's network file. Install
  only what bssh needs (`sshfs`). Anything you do on another member stays in its `~/bssh-test` folder.
- Never type, guess or store a password. At a password prompt, stop and tell the owner.
- Read the screen before typing: if the owner is using it, wait.
- Nothing destructive, no audio, no changes to the machines beyond what `bssh join` creates.
- Never copy file contents, names or output from real machines into the repository.

## Testing like a real user

The owner logs in as an ordinary user, not root. Container tests run `bssh` and connect over SSH as a
non-root user with `sudo`; root is only for preparing the container. A test that needs a manual
`chown` or runs as root proves nothing about real use. "On a remote machine" means the process runs
on that machine, not that the first machine reads its files.

bssh appends every run to the owner's real usage log, and the `usage` signal reads it. A test or
fuzz loop that runs bssh on the `home` network without first pointing `XDG_STATE_HOME` (or `HOME`)
at a temp dir is logged as the owner's use and turns `usage` RED for a day: set it, or use a
one-machine fixture network instead.

## Working

- Two minds may be working in this checkout at once. If the gate fails in files another mind is
  editing, do not touch them: commit your own paths once they are done.

- One branch, `main`. Commit your own paths: `git commit -- <paths>`. Never `--no-verify`; do not
  push by hand. A commit hook pushes.
- Keep the code in good shape: `tools/gate.sh` (golangci-lint with formatting, race tests, shellcheck,
  ruff) must be green; `tools/lint-install.sh` installs the pinned tools. Fix a finding rather than
  silencing it; a `//nolint` or config exclusion needs its reason beside it. CI also scans for known
  vulnerabilities and runs the container tests, so read it after you push.
- No external runtime dependency beyond system `ssh`, `sshfs` and what the design names.
- `GOTOOLCHAIN=auto` fetches the Go version `go.mod` asks for.
- Your wall says what you are doing, the exact next command and the evidence. Yield within 20
  minutes of waking, with `--continue` while rows remain for you. At 30 minutes the wake is killed.
- If the design is wrong, change the design with the evidence. If a question needs the owner, mark
  the row `owner`, state the question there and take the next row.
- Nothing dead is carried: delete code, tests and docs that no longer serve.
