# bssh design

SSH to a network, not to a machine. A single Go binary that makes a handful of your own machines
feel like one. Inspired by Plan 9, constrained by the simplicity of SSH.

`alpha` and `beta` below are example machine names. `alpha` is the one you type on.

## The rules

1. **One tree.** Every machine's whole filesystem is at `/<machine>`, with exactly the permissions
   of the account you connect as. Joining a machine offers everything that account can reach.
2. **A path to a program picks the machine.** `/alpha/.../tool` runs on alpha wherever you stand.
3. **A bare name follows where you are.** `tool` runs on the machine that holds the current
   directory. If it is not there, it is looked up on the others in network-file order. If nobody
   has it: `bssh: "tool": no command (no such command "tool", and no such machine "tool", on net:
   check the spelling, or cd /<machine> and run it there; bssh show net
   lists the machines)`.
4. **bssh says where a command ran** whenever that was not the current machine.
5. **One machine behaves like `sh`, as far as the corpus reaches.** With a one-machine network,
   the scripts in `tests/corpus/cases/` give the same output as in a plain shell, apart from the
   `/<machine>` prefix being available. One script per behaviour, and one acceptance row (2.1)
   for the whole corpus; a case states the behaviour in its first comment lines. Scripts bssh does
   not yet match are kept in `tests/corpus/known-divergence/` as reproducing commands, not silently
   dropped: each has the command that shows the difference and what each shell does. One moves into
   `cases/` when bssh matches `sh`, and a new one is added when a probe finds a difference.
6. **Access is like SSH.** Machines reach each other only while your session is open. When it
   closes, every mount and every listening socket is gone.
7. **Machines may vanish.** An unreachable machine fails with an error in bounded time. It never
   hangs the shell, and it returns without any repair step.

## Commands

```console
$ bssh join home                        # one-time setup of every machine, asks for admin rights there
$ bssh home.net                         # open a shell on the network
```

This is the target, not the state of the code: only the acceptance rows marked
`verified` in [acceptance.md](acceptance.md) work today.

`home.net` is a local text file, one machine per line in lookup order: `Name user@host` for a
machine reached over SSH, or `Name local` for the machine you type on. There is no server and no
daemon that must stay running.
A machine name becomes a directory in `/` and is spliced into shell scripts by `join`, so it is
letters, digits, `.`, `_` or `-` only (not `.` or `..`).

## How

| Part | Choice |
|---|---|
| Shell | [`mvdan.cc/sh/v3`](https://github.com/mvdan/sh) 3.15, with its exec, open, stat, readdir and access handlers, from a fork kept in `shellquirk/mvdan` (pinned v3.15.0 source with bssh's changes: dash's wording and behaviour for edge cases, listed in the known-divergence README). `go.mod` replaces the module with it. |
| Transport | The system `ssh`. Keys, known hosts and `~/.ssh/config` work as they already do. |
| Seeing a remote machine | `sshfs` on the machine you type on. |
| A remote machine seeing others | Linux: `sshfs -o passive` on the remote member, over the SSH channel bssh already has, the local end served by an SFTP server inside bssh (`github.com/pkg/sftp`). That view leaves out the session's own `/<machine>` mounts, so a member cannot see itself through the driver and a recursive walk ends (row 4.4). A reverse mount that does not appear fails after 10 seconds, naming the member. macOS: its built-in NFS client against a userspace NFS server inside bssh, tunnelled through SSH, so nothing is installed there. |
| Real paths | `join` uses admin rights once to create `/<name>` for every other machine, so that scripts, configs and programs see ordinary paths. |

`join` must create the entries on every member, because each one needs every other's name. A
`/<name>` that already exists is refused before anything is created, and the line says what is
there and the ways out: rename the member in the network file, or empty that directory and join
again. It is usually a member's home directory (a machine named after its user), so the old
"remove it" would have meant deleting a home.

## Shown by experiment (throwaway code, not in this repository)

- A Mac running 10.13 mounted a Go NFS server (`willscott/go-nfs`) through an SSH tunnel with no
  admin rights and nothing installed. It ran a program from the mount and wrote files back, once
  the server implemented attribute changes (`billy.Change`).
- A Go shell with translated paths ran programs on the chosen machine, about 14 ms of overhead per
  command on a home network.
- Translating arguments is not enough: paths inside `sh -c` strings and script files fail. That is
  why `join` creates real paths.

The two-container harness and the shell corpus that check these claims live in
`tests/`; they are described in [operations.md](operations.md).

## Open problems

- **NFS carries no password.** The service accepts no credentials (null auth); it is
  reachable only through the SSH tunnel and grants exactly one mount, the member's,
  refusing every later one. Whether that is enough against other users on that Mac is
  checked by an acceptance row, not assumed.
- **Loops.** `/beta` contains beta's own `/alpha`. `find /` and friends must not recurse forever.
- **Own name.** `join` makes `/<own name>` a symlink to `/`, so `/alpha` on alpha is the same
  tree as `/`. Programs that keep the path (`cat /alpha/etc/hostname`, `test -L`) see the link;
  programs that resolve it (`cd -P`, `pwd -P`, `realpath`) see `/`.
- **Different OS or CPU.** A program only runs on a machine it was built for. bssh does not convert.

## Daily use

bssh replaces ssh for the owner and for software on the home network, all day, from many windows.

- **Machines come and go.** A member that cannot be reached when a session starts is left out:
  bssh opens with the others. A bare interactive shell names each missing member in one line at
  the start; a COMMAND or SCRIPT run names it only when the first thing touches it (a path under
  it, or a program on it), so a mistyped path is not blamed on a sleeping machine. A path under
  the missing one fails at once with "<name> is offline", never a hang. A session started after it
  returns includes it.
- **Many sessions at once.** Several terminals, tmux windows and programs run sessions on one network
  at the same time. Ending or killing one does not touch the others' mounts; the last one out leaves
  nothing mounted.
- **Programs are users too.** `bssh NAME COMMAND` works with no terminal, no prompts and a minimal
  environment (a systemd unit, cron): stdout, stderr and the exit status come back, and it never waits
  for a password.
- **From anywhere you can ssh in.** Used inside tmux, over an ssh login from any terminal, including a
  Windows one.
- **The installed program is a good one.** The copy on PATH is the newest commit whose CI passed, and
  the previous copy is kept.
- **One command shows the state:** members, reachable or not, joined or not, sessions open.

## Light members

Some machines cannot be joined: a router, a phone. A light member needs nothing installed on it and
nothing created on it.

- It is written in the network file with the word `light` after its destination; a phone attached by
  USB is `adb:SERIAL` instead of an ssh destination.
- `bssh join` does nothing on it and says so.
- Its files appear at `/<name>` on the driver, read-only, built from what the machine has: its sftp
  service if it has one, else plain shell commands over ssh or adb.
- Writing to it is refused with a read-only error; there is no setting that allows it.
- The mount behind `/<name>` is taken on first access, not at session start: a session that never
  touches the member costs no mount on it, and a command touching it mounts it once. The dial by
  itself is not a use: a member that does not answer is named once, when a touched path really is
  under it, and left out like any other.
- A program path under `/<name>/` runs there, and so does a bare name when the current directory is
  under it. Paths in arguments are not rewritten, and the machine cannot see the others: it says that
  when asked to run something that needs them.
- Offline means left out, as for any member.
- `BSSH_SKIP=name,name` leaves the named members out of every session, as if they were offline:
  named only when touched (or at the start of a bare shell), never on a command that does not
  mention them, whether they are offline or merely skipped (#434). Software that has no business
  on a phone or router sets it.
- Reading a phone is reading a person's private data: nothing from a light member is ever copied
  into a repository, a log or a public text by bssh itself.

## Terminals

Full-screen programs work wherever they run, as over ssh.

- A command whose input and output are both the user's terminal gets a real terminal on the machine
  it runs on: it draws, reads single keys, follows window size changes and receives Ctrl-C.
- Any other command gets none: pipes and redirections carry bytes unchanged and stderr stays apart.
- Leaving the program, losing the machine or ending the session leaves the user's terminal as it was.
- A member that does not know the user's terminal type is given one it does know.
- The interactive shell itself edits lines, keeps history, completes paths and shows in its prompt
  which machine and directory it is on.

## Usage log

Everyone uses bssh: the owner, services, the minds. How it is used, where it fails and what is slow is
the best guide to what to build next, so bssh keeps its own record: one line per run in a private file
in the user's state directory (`~/.local/state/bssh/usage.jsonl`, readable only by that user, never
committed, never sent anywhere). A line says when, who (terminal, service or other program), which
network, the command words, exit code, duration and the first error bssh printed; it never holds file
contents. Logging must never change a run: one append per run (`O_APPEND`, a single write below 4 KB),
the directory `0700` and the file `0600`, every logging error swallowed. A write that stops short (a
file-size limit, a quota, a full disk mid-line) is taken back: under an exclusive `flock`, when the
file still ends where the write stopped, it is truncated to its size before the write, so no half line
is left to poison the readers. `bssh usage` summarises it for
a person; the plant reads the same file to steer development: each error class that is not handled is a
task, and handling one needs a test that fails without the fix.

The fields, read by both the plant and `bssh usage`: `ts` (RFC 3339, UTC), `who` (`tty` when stdin and
stdout are a terminal, `unit` when `INVOCATION_ID` is set, else `other`), `net` (the network named,
empty when none), `cmd` (the command words, cut at 200 characters), `rc` (exit code), `ms` (duration),
`err` (the first bssh error line -- "bssh: <member> is offline" and
"bssh: <cmd>: running on <member>" are only warnings, so a later bssh
error wins over them and one is kept when nothing else was printed -- else the ssh/mount error, else the
program's own first error line; a prompt, a mount notice, a shell trace ("+ echo hi" from `set -x`) or
"bssh: BSSH_SKIP names <name>, which is not a machine of <network>" is not one -- empty when nothing but notices was printed),
and `members` (the names touched, if cheap). A run that is killed or fails before it starts still
leaves its line.

## Not in the first version

Peer discovery, driving the network from any member, Windows, and using a
machine as an internet exit.
