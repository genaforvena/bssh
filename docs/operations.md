# How this repository is built

Four [Mishe](https://github.com/genaforvena) minds work here: `builder` writes code, `breaker`
tests and reviews it, `docs` keeps the documentation true, and `novice`, a small model that has only
the README and these docs, uses bssh the way a newcomer would and reports where it fails. The rules
they follow are in [AGENTS.md](../AGENTS.md).

- `tools/gate.sh` is the quality gate: build, module tidiness, golangci-lint (with vet, staticcheck,
  security and formatting checks), race tests, shellcheck and ruff. `tools/lint-install.sh` installs
  the pinned versions. It runs before every commit that touches code. CI runs the same script, plus a
  vulnerability scan and the container tests for every landed or verified row.
- Every commit on `main` is pushed automatically (`tools/post-commit-push.sh`).
- `duties.json` and `checks/` are the detectors: acceptance rows still open, the gate, unpushed
  commits, CI, reachable vulnerabilities, documentation lagging behind code, leftover test containers and disk use.

## Tests

Test machines are Docker containers named `bssh-*`, at most 2 at a time, 512 MiB
and 1 CPU each, removed afterwards; the safety rules are in
[AGENTS.md](../AGENTS.md).

- `tests/harness/two-containers.sh 'COMMAND'` starts two `alpine` containers
  running `sshd`, runs `COMMAND` with `node1` and `node2` exported, and removes
  them even on failure. `tests/harness/row-1.1.sh` is the check for acceptance
  row 1.1.
- `tests/harness/row-1.2.sh` is the check for acceptance row 1.2: it builds
  `bssh` and, inside two nodes, proves `bssh join` refuses a name already in `/`,
  that a member's `sudo` asks for a password and the prompt is answered through
  a terminal, and that join otherwise creates every name on every member.
- `tests/harness/row-1.3.sh` is the check for acceptance row 1.3: inside two
  nodes (started with FUSE, `BSSH_DOCKER_ARGS`), it joins the network and feeds
  a session commands; `/<machine>` must show the other machine's filesystem,
  readable and writable, and the sshfs mount must be gone afterwards.
- `tests/harness/row-1.4.sh` is the check for acceptance row 1.4: inside a
  session on alpha, `/beta/etc/hostname` must be beta's hostname both from
  `sh -c '...'` and from a script file kept on beta and run as
  `sh /beta/tmp/script.sh`, and `uname -n` must say each one ran on beta, not
  merely read the mount from alpha. Needs the FUSE arguments.
- `tests/harness/row-1.6.sh` is the check for acceptance row 1.6 (the reverse
  direction): in one session on alpha, an `ssh` to beta runs a process there
  that must read and write alpha's files at `/alpha`, and beta must have no
  sshfs mount afterwards. The nodes need `openssh-sftp-server`, the local end
  of the reverse channel.
- `tests/harness/row-1.5.sh` is the check for acceptance row 1.5: after join,
  each member's own name is a symlink to `/`, and in a session on the remote
  member `/beta` shows beta's `/etc/hostname` while `pwd -P` there prints `/`.
- `tests/harness/row-2.1.sh` is the check for acceptance row 2.1: in one
  `bssh-*` container it installs dash and runs
  `tests/corpus/run.sh --bssh '/bssh /home.net'` on a network file holding only
  `me local`, so every corpus case must print the same stdout and exit with the
  same status under dash and under bssh (the container's own `sh` is busybox).
- `tests/harness/row-2.2.sh` checks row 2.2: `cd`, a redirect, a wildcard, a
  pipe and `test` over network paths in a two-machine session.
- `tests/harness/row-3.1.sh` through `row-3.5.sh` check rows 3.1-3.5: a program
  path runs on its machine with the cwd kept, a bare name runs where the cwd
  is, a missing name falls back in network-file order then exits 127, bssh says
  where a command ran off the current machine, and exit status, stdin, stdout,
  stderr, odd filenames and Ctrl-C behave as locally.
- `tests/harness/row-4.1.sh` checks row 4.1: while a session keeps both mounts
  open, a second ordinary user on each node must not reach the driver's files
  through them.
- `tests/harness/row-4.2.sh` checks row 4.2: a session ended normally and one
  killed with SIGKILL leave no mounts, processes or sockets on either node.
- `tests/harness/row-4.3.sh` checks row 4.3: with beta cut off the network, a
  read of `/beta/...` fails inside a timeout instead of hanging, and works again
  when beta is back, with no repair step.
- `tests/harness/row-4.4.sh` checks row 4.4: `find /` and `du -s /` end on their
  own, despite each machine's tree containing the other.
- `tests/harness/row-4.5.sh` checks row 4.5: with beta joined and then its ssh
  port pointed at a listener that accepts and never answers (drops packets,
  rather than refuses), bssh must name beta and exit inside 20 s, never
  silently and never at the TCP timeout.
- `tests/harness/row-5.1.sh` checks row 5.1 on a one-machine network: in a real
  terminal, the prompt, backspace editing, history recall and completion work.
- `tests/harness/row-7.1.sh` checks row 7.1 in one container as an ordinary
  user: `bssh` alone lists the config directory, the network home and what to
  type; `bssh networks` prints home; and `bssh show home`, without hanging on
  an unreachable member, prints the file, the members in lookup order, and for
  each whether it is reachable and joined.
- `tests/harness/row-7.2.sh` checks row 7.2 in one container as an ordinary
  user: `bssh new work` creates `work.net` and `bssh networks` lists it; `bssh
  add` adds the local machine and an SSH destination; `bssh show` prints them
  in order; a second `new` must not overwrite the file; `add` to an unknown
  network must not create it.
- `tests/harness/row-7.3.sh` checks row 7.3: an unknown network name lists the
  known ones for `bssh`, `show` and `join`; a network not joined says `bssh
  join home`; a one-machine network needs no `sshfs`; a remote member without
  it says how to install it. `row-7.3-mount.sh` is the failed-mount half: in a
  container where the kernel refuses the FUSE mount, bssh says the mount was
  refused and gives up at once.
- `tests/harness/row-7.4.sh` checks row 7.4 with a fake `sudo` on PATH that
  records its script: join runs sudo as a non-root user, names the machine and
  the paths it will create before the password prompt, and the script creates
  `/alpha` as a link to `/`.
- `tests/harness/row-7.5.sh`, `row-7.6.sh` and `row-7.7.sh` check rows 7.5-7.7:
  a network is found by name or file name from any directory; join can run
  again after it stopped half way; words after the network name are a command
  line unless the first is a script file.
- `tests/harness/row-8.1.sh` checks row 8.1: in a real terminal, on a second
  member reached over SSH, `tty` succeeds and `vi` draws, takes single keys and
  returns to the shell. `tests/harness/row-8.2.sh` checks row 8.2 the same
  way: `stty size` on the member follows a resize of the pty. Both need the
  FUSE arguments AGENTS.md names.
- `tests/harness/row-8.3.sh` checks row 8.3: through a real terminal, on beta,
  Ctrl-C ends `sleep` and Ctrl-D ends `cat`, each time the prompt comes back
  and the session stays open. `tests/harness/row-8.6.sh` checks row 8.6 on a
  one-machine network: keys bssh's own line editor would act on (Ctrl-W,
  Ctrl-U, Tab) reach `vi`, proven by the files it writes.
  `tests/harness/row-8.7.sh` checks row 8.7: beta has no terminfo for the
  user's `TERM=tmux-256color`, and `vi` there must still draw and take keys.
- `tests/harness/row-8.4.sh` checks row 8.4 in one container, inside a tmux
  pane so bssh's own stdio is a real terminal: all 256 byte values survive a
  pipe unchanged (NUL checked apart), a command's stdout and stderr stay
  separate, a piped or redirected command sees no terminal even from that
  interactive session, and the pane's `stty -a` is unchanged afterwards.
- `tests/harness/row-8.5.sh` checks row 8.5: after a program ends, a machine
  drops or the session is killed, the pty's `stty -a` is as before bssh
  started and a typed line still echoes and edits.
- `tests/harness/row-6.0a.sh` checks rows 6.0a and 6.0b, the NFS service for
  members without `sshfs`: beta reports Darwin through a stand-in, and a
  userspace NFS client (the stand-in for `mount_nfs`) reads, creates, chmods
  and renames through the tunnel, a second mount is refused, and the mount
  stops with the session. It needs the FUSE arguments AGENTS.md names.
- `tests/harness/row-9.1.sh` checks row 9.1 with three members: after join, gamma
  becomes silent (a listener accepts and answers nothing), and both `bssh NAME COMMAND`
  and an interactive session must open within 20 s, name gamma once, work with alpha and
  beta, and fail at once on `/gamma/...` with "gamma is offline".
- `tests/harness/row-9.2.sh` checks row 9.2 with two sessions at once, each reading beta
  in a loop: ending one leaves the other readable, SIGKILLing the other while the first
  runs leaves the first mounted and reading, and the last one out leaves nothing.
- `tests/harness/row-9.2-nfs.sh` checks the NFS half of row 9.2: beta stands in for
  macOS (Darwin `uname`), two sessions run at once with a userspace NFS client each
  re-reading a marker through its own mount. Ending one leaves the other reading,
  SIGKILLing it leaves the other reading and mounted, and after the last nothing is
  mounted. Each mount keeps its own results file and `umount` stops only its client.
- `tests/harness/row-9.3.sh` checks row 9.3 in the environment of a systemd user unit:
  `setsid`, `env -i` plus PATH, no controlling terminal, stdin from `/dev/null` (the
  containers have no systemd; the harness says so). stdout, stderr and the exit status
  must come back separately, a command that would read the terminal must fail at once,
  and a member needing a password for join must fail quickly saying to run
  `bssh join beta`.
- `tests/harness/row-9.5.sh` checks row 9.5 with three members: gamma is made
  silent, `bssh join` must exit non-zero naming gamma while still joining beta,
  then gamma returns and a second run must exit 0, say beta is already joined
  and join gamma.
- `tests/harness/row-9.6.sh` checks row 9.6: three sessions run on the network,
  and `bssh show` must list each with its pid, start time and terminal; ending
  one leaves two listed and drops its pid; with none running it lists none.
- `tests/harness/row-9.4.sh` checks row 9.4 through the pty chain of an ssh
  login: a `script` pty (TERM=xterm-256color), tmux in it (pane TERM
  tmux-256color), bssh in the pane. On beta, `tty` succeeds and TERM is the
  pane's; `stty size` follows a resize of the outer tmux window; `vi` draws
  UTF-8 text that reads back exact; detach keeps the session, re-attach runs a
  typed command, and bssh ends with status 0.
- `tests/harness/row-9.7.sh` checks row 9.7 without containers: `tools/install.sh`
  on a scratch clone, against a fake CI source, must install the newest commit
  with a passing run (never a newer one), keep the previous copy as `bssh.prev`,
  and the `installed` signal must say which commit and whether CI passed.
- `tests/harness/row-9.9.sh` checks row 9.9 with three nodes in two networks:
  network one is `alpha local, beta node2`, network two `alpha local, beta
  node3`, so both sessions want `/beta` on alpha for a different machine. The
  first session holds `/beta`; the second must either read its own member or be
  refused with "already mounted by ...", never read network one's tree, and
  after both end nothing may stay mounted. Needs the FUSE arguments. A
  holder whose mount vanished (a lazy unmount after a dead sshfs) is not
  reused for a later mount at the same point and, ending, unmounts only a
  mount that is its own: `internal/session/holder_test.go` checks the mount
  table reading for a forward sshfs mount, the member match, and that a back or
  nfs mount is asked for on the member over ssh (a stub answers as one with and
  without it) instead of being trusted.
  `internal/session/holder_signal_test.go` checks the other end of it: a
  SIGTERM or SIGHUP on the holder (a service stop, a hangup) ends its mount as
  the last drop does -- unmount, socket and state file removed -- instead of
  the process dying at once and leaving them; SIGKILL stays uncatchable.
- `tests/harness/row-10.1.sh` checks row 10.1 in one container: the network file
  accepts `NAME DEST light` and `NAME adb:SERIAL`, `bssh show` marks them light
  and says whether each answers, and a bad serial or destination is explained.
- `tests/harness/row-10.4.sh` checks row 10.4: `BSSH_SKIP=beta` leaves beta out
  of a session silently until a command touches `/beta`, which names it once
  in the failing line, and there is no `/beta`, while the same session
  without the variable has `/beta`; `BSSH_SKIP=beta,gamma` reports the unknown
  gamma and still skips beta; join with `BSSH_SKIP=beta` names beta and creates
  nothing on it.
- `tests/harness/row-10.2.sh` checks row 10.2 with a light ssh member whose
  sshd has no sftp and no stat (dropbear and busybox): `ls`, `cat`, `find` and a
  copy out of `/<name>/...` work, a write fails read-only, `bssh join` creates
  nothing on it, and a program under it runs there. `row-10.3.sh` checks the
  same behaviours for an `adb:` member, driven by a stand-in `adb` that
  forwards to a container, including names with spaces and a 50 MB read.
- `tests/harness/row-10.5.sh` checks row 10.5: a light member that answers but
  stalls makes a listing or read give up within 30 s with a clear error,
  without hanging the session or the other members.
- `tests/harness/row-10.8.sh` checks row 10.8: a light member is mounted
  lazily, on first access to `/<name>`, not at session start, and a bare name
  in a directory under it runs on it while the same name outside is not found
  and does not dial it.
- `tests/harness/row-10.9.sh` checks row 10.9: a directory listing of a light
  member costs one command per directory and repeats none within a session,
  counted on the member's own command log rather than by timing.
- `tests/harness/row-10.10.sh` checks row 10.10 in one container with FUSE: a
  light member whose address refuses connections is left out of the session
  like any offline member, instead of failing it.
- Every harness that runs `bssh` builds it first and runs it in throwaway
  `bssh-*` containers: two-member tests use `two-containers.sh`, one-member
  tests start their own node, and the ones needing mounts pass the FUSE
  arguments AGENTS.md names. Harnesses exist for rows that are not yet
  `verified` too: they prove what the code does when run, not that the row is
  accepted.
- `tests/harness/row-11.1.sh` checks row 11.1: every bssh run, including one
  killed or failed before it starts, appends one line to
  `$XDG_STATE_HOME/bssh/usage.jsonl` (time, who ran it, network, command words,
  exit code, duration, first error line). `row-11.2.sh` checks that logging
  never changes a run: an unwritable or missing log directory, a full disk or a
  read-only home leave output, exit code and speed as they were, 20 runs at once
  never interleave or cut a line, and the file holds no file contents.
  `row-11.2-partial.sh` is the short-write case: a line cut by `ulimit -f` must
  not leave a half line in the log.
  `row-11.3-damaged.sh` is the damaged-log case: a junk line over 64 KiB
  between whole records must not stop the summary (the runs around it still
  count, exit 0), and an unreadable log must fail with a message naming it.
  `tests/harness/row-11.3.sh` checks row 11.3 (`bssh usage`) with a fixed,
  read-only log in one container. `tests/harness/row-11.4.sh` checks row 11.4:
  `checks/usage.py` reports a day of runs, the failure rate and each error not
  yet handled, and is UNKNOWN without a usable log. `tests/harness/row-11.5.sh`
  checks row 11.5: the scraping duty is gone from `duties.json`, the `usage`
  duty is the only reader of failed commands, and the scraping script is
  retired. The `usage` duty runs in the plant once a release carrying it is
  activated. Only the owner's own use counts: rows on a fixture network (a
  path, or a bare name that is not configured in the bssh config dir) or a
  test binary are skipped, `--network home --network router` names the
  configured networks, and "exit status N, no error line"
  (a command's own exit code) and a bssh warning on a successful run are
  listed apart, never RED. An error counts as handled once it is listed in
  `.mishe-tauftauf/usage-handled.txt` with the test or commit that covers it;
  an `epoch TS` line there ignores rows older than TS, so a settled class
  cannot keep the check RED for a day, while a new class still turns it RED.
  Many rows have none yet: 6.1 and 8.8 (real
  macOS hardware), and the owner-only 9.8 and 10.6-10.7 (6.0b is checked by
  row-6.0a.sh).
- Named helpers that are not one row: `dead-mount.sh` checks that a member
  mount which stops answering does not keep the holder or the next session
  waiting; `remote-cwd.sh` checks that a command run on another member from a
  directory outside every `/<machine>` tree starts in the same directory
  there; `race-offline-notice.sh` keeps the offline-notice race covered: it
  runs concurrent touches of `noteOffline` under `go test -race`, without
  Docker, and fails if the guard is removed; `row-9.11-attack.sh` attacks the
  unknown-machine path and the member-name-as-command line with two real
  containers, joined and mounted (the unit tests mount nothing); and
  `row-9.12-network-name-collision.sh` checks that a member named like its
  own network is still treated as a machine, in `show` and in the shell.
- `tests/corpus/run.sh` runs every `tests/corpus/cases/*.sh` under `dash` (plain
  `sh` where dash is not installed) and under `bash --posix`, and compares
  stdout and exit status (corpus sanity, no bssh needed). The cases are written
  against dash, so on a busybox `sh` the sanity run may fail on behaviour dash
  accepts. `--bssh 'bssh net'` compares the first shell with bssh once a
  one-machine network exists; `--only NAME` and `--keep` narrow and preserve a
  run.
- `tests/corpus/known-divergence/` holds scripts run.sh does not run: each one
  differs between bssh and at least one reference shell and stands as a
  reproducing command for a shell bug. Its README gives the measured matches
  (bssh against dash, alpine busybox ash and bash --posix, which disagree with
  each other, dash across versions too; first measured 2026-12-11 at `bb08e0c`,
  re-measured as the corpus changes, each entry naming the HEAD it was measured
  at, and a script's own header carrying its latest re-measurement), so compare
  against the shell you mean. Run one from a scratch directory: several write
  files beside themselves when run in place.
  Many match one reference and not the other; a few, such as
  `shift-out-of-range.sh`, match both, and there it is `bash --posix` that differs.
  Move one into `cases/` when bssh matches the reference.
