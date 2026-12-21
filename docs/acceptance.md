# Acceptance

The definition of done. `builder` moves a row to `landed` when the code and its automated test are
committed. Only `breaker` moves it to `verified`, after running the test and trying to break it.
Statuses: `todo`, `landed`, `verified`, `owner` (needs the owner, for example real hardware).
Machines in tests are Docker containers.
A row is not `verified` while its container test fails or has not run in CI. The test must exercise
the wording of the row itself, not a nearby behaviour that is easier to produce.

| ID | Behaviour | Status |
|---|---|---|
| 1.1 | A test harness starts two throwaway containers running sshd, and removes them afterwards, even on failure | verified |
| 1.2 | `bssh join` sets a member up as an ordinary user whose `sudo` **requires a password**: the user is prompted for it once per machine; a name that already exists in `/` is refused | verified |
| 1.3 | After join, `/<machine>` shows that machine's whole filesystem during a session | verified |
| 1.4 | During a session started on the driver, `sh -c` and a script file **executing on the remote member** (check with `uname -n`) resolve `/<driver>/...` paths | verified |
| 1.5 | `/<own name>` works on every machine; what programs see there is documented | verified |
| 1.6 | During one session started on the driver, a process on the remote member reads and writes the driver's files at `/<driver>`. The test starts no second session; nothing stays mounted after exit | verified |
| 2.1 | One-machine network: a corpus of scripts gives identical output and exit codes in `sh` and in bssh | verified |
| 2.2 | `cd`, redirects, wildcards, pipes and `test` work on network paths | verified |
| 3.1 | A path to a program runs it on that machine, with the current directory kept | verified |
| 3.2 | A bare name runs on the machine holding the current directory | verified |
| 3.3 | A missing bare name is looked up in network-file order; then `no command`, exit 127 | verified |
| 3.4 | bssh says where a command ran when it was not the current machine | verified |
| 3.5 | Exit status, stdin, stdout, stderr, odd filenames and Ctrl-C behave as they do locally | verified |
| 4.1 | Another user on a member cannot reach the file service | verified |
| 4.2 | Closing the session, or killing it, leaves no mounts, sockets or processes anywhere | verified |
| 4.3 | A machine that drops mid-session fails in bounded time and works again on return | verified |
| 4.4 | Recursive commands over `/` terminate | verified |
| 4.5 | A member that is already offline when the session starts: within 20 s bssh says which member it cannot reach and either opens without it or exits; it is never silent and never waits on the TCP timeout. Tested with an address that drops packets, not one that refuses | verified |
| 5.1 | Interactive use: line editing, history and completion of paths are good enough for daily work, and the prompt shows machine and directory | verified |
| 6.0a | The NFS file service for members without `sshfs` (macOS): a userspace NFS client can read, create, chmod and rename through it; a second mount is refused; it stops with the session | verified |
| 6.0b | A member that reports Darwin is served over that NFS service through the SSH tunnel and mounted with `mount_nfs`; no Linux-only command (`mountpoint`, `fusermount`) is run on it. Tested with a stand-in for the remote commands | verified |
| 6.1 | macOS 10.13 as a member: join, mount and run, with nothing installed there | owner |
| 7.1 | `bssh` with no arguments lists the networks, where they are kept and what to type next; `bssh networks` and `bssh show NAME` print the file path, members, lookup order, and for each member whether it is reachable and joined | verified |
| 7.2 | `bssh new NAME` and `bssh add NAME MEMBER SSH-DESTINATION` create and extend a network without editing files by hand | verified |
| 7.3 | Every error a person can cause says what to type to fix it (unknown network lists the known ones; not joined says `bssh join NAME`; missing `sshfs` says how to install it) | verified |
| 7.4 | `bssh join NAME` needs no flags and says what it will create on which machine before asking for a password | verified |
| 7.5 | `bssh NAME`, `bssh NAME.net` and `bssh join NAME` find the network wherever you stand | verified |
| 7.6 | `bssh join NAME` can be run again after a join that stopped half way (for example at a password): it does the members that are missing and says which were already done | verified |
| 7.7 | `bssh NAME COMMAND ARGS...` runs the command line and returns its exit status, as ssh does; a script file still runs as a script | verified |
| 8.1 | Terminal rows (8.x) are tested through a real terminal, by what is on the screen, not by exit status. On another member `tty` succeeds, and a full-screen program (an editor, a pager) draws, takes single keys and returns to the shell on quit | verified |
| 8.2 | Resizing the window reaches the program on the other member | verified |
| 8.3 | Ctrl-C and Ctrl-D reach the program there, not bssh; the session stays open | verified |
| 8.4 | With a pipe or redirection no terminal is allocated: binary data arrives unchanged and stderr stays separate, also from an interactive session | verified |
| 8.5 | After the program, a dropped machine or a killed session, the local terminal echoes and edits normally | verified |
| 8.6 | A full-screen program on the driver works from the interactive shell: no keystroke is eaten by bssh | verified |
| 8.7 | A member without the terminal type of the user (an old system, `TERM=tmux-256color`) still runs the program | verified |
| 8.8 | An editor and a process viewer on the real macOS member, from `bssh NAME` | owner |
| 9.1 | Offline members: with one of three members unreachable (an address that drops packets), `bssh NAME COMMAND` and an interactive session open within 20 s, name the missing member once, work with the others, and a path under the missing one fails at once with "<member> is offline". Supersedes the "or exits" of 4.5 | verified |
| 9.2 | Two sessions on one network at the same time, started in different terminals: both work; ending the first leaves the second's mounts usable; killing the second with SIGKILL while the first runs leaves the first working; after the last one nothing is mounted anywhere. The same with the NFS member (the NFS half fails: tests/harness/row-9.2-nfs.sh, "the client went away with A, while B still runs") | landed |
| 9.3 | `bssh NAME COMMAND` from a systemd user unit (no terminal, `env -i` plus PATH): output, stderr and exit status come back, a command that would prompt fails instead of waiting, and a member needing a password for join says to run `bssh join NAME` | verified |
| 9.4 | Inside tmux inside an ssh login (a pty chain, TERM=tmux-256color and xterm-256color): a full-screen program on another member draws, resizes with the outer window and ends cleanly, UTF-8 intact, tmux detach and re-attach keeps the session | verified |
| 9.5 | `bssh join NAME` over several members joins the reachable ones, names the unreachable ones, exits non-zero, and running it again later finishes only those | verified |
| 9.6 | `bssh show NAME` also lists the sessions open on the network now (pid, since when, from which terminal) | verified |
| 9.7 | The installed program is the newest commit with a passing CI run, never a newer one; the previous copy stays as `bssh.prev`; the `installed` signal says which commit and whether CI passed | verified |
| 9.8 | The owner's week: `bssh` used instead of ssh from the living-room Windows terminal and tmux on the driver for several days, with the failed commands in the usage log all handled | owner |
| 9.9 | Two networks on one driver, each with a member of the same name on a different machine, want one mount point at once: the second session is refused, saying which network's member already holds the point and to unmount it or use one network, and it never reads the first network's tree; after both end nothing stays mounted (harness: `tests/harness/row-9.9.sh`) | verified |
| 10.1 | The network file accepts `NAME DEST light` and `NAME adb:SERIAL`; `bssh show` marks them light and says whether each answers; a bad serial or destination is explained (harness: `tests/harness/row-10.1.sh`) | verified |
| 10.2 | A light ssh member that has no sftp service and no `stat` (a container running dropbear and busybox): `ls`, `cat`, `find` and a copy out of `/<name>/...` work in a session, a write fails with a read-only error, `bssh join` creates nothing on it, a program under it runs there (harness: `tests/harness/row-10.2.sh`) | verified |
| 10.3 | An `adb:` member, tested with a stand-in `adb` on PATH that forwards to a container (shell, pull, exec-out with binary data): the same behaviours as 10.2, including a file with spaces and non-ASCII names, and a 50 MB file read (harness: `tests/harness/row-10.3.sh`) | verified |
| 10.4 | `BSSH_SKIP=a,b` leaves those members out of a session and out of join; a skipped member is named only when a session touches it (or at the start of a bare shell), like an offline member; an unknown name in the list is reported | verified |
| 10.5 | A light member is slow or stalls: a listing or read gives up within 30 s with a clear error and does not hang the session or other members | verified |
| 10.8 | A light member is mounted lazily, on first access to `/<name>`: a session that never touches it costs no mount, and a command touching it still works (harness: `tests/harness/row-10.8.sh`) | verified |
| 10.9 | A light member's directory listing is one round trip per directory, cached for the session: 120 entries list in one command, not one per name, and a lookup after the listing sends nothing more (harness: `tests/harness/row-10.9.sh`) | verified |
| 10.10 | A light member that does not answer is left out of the session like any other offline member: a command that never touches it succeeds without mounting it, and a path under it fails at once with "<member> is offline" (harness: `tests/harness/row-10.10.sh`) | verified |
| 11.1 | Every `bssh` run (a command, a script, `show`, the shell, a failed start) appends one line to a private usage log in the user's state directory: time, who ran it (a terminal, a service, or another program), the network, what was asked (the command words, cut at 200 characters), exit code, duration, and the first error line bssh printed. A run that is killed or fails before it starts still leaves its line (harness: `tests/harness/row-11.1.sh`) | verified |
| 11.2 | Logging never changes a run: an unwritable or missing log directory, a full disk or a read-only home leaves the command's output, exit code and speed as they were; 20 runs at once never interleave or cut a line; a short write (a file-size limit, a quota, a full disk mid-line) never leaves a cut line that `bssh usage` cannot read; the file is readable only by its user and holds no file contents (harness: `tests/harness/row-11.2.sh`, `tests/harness/row-11.2-partial.sh`) | verified |
| 11.3 | `bssh usage [--since 24h]` prints from the log: runs per day, how many failed, the most common errors each with one example command and a count, the slowest commands, and who ran them (terminal, service, other); an empty or missing log says so in one line (harness: `tests/harness/row-11.3.sh`) | verified |
| 11.4 | The plant reads the log (not terminal windows): a check reports the last day's runs and failure rate, each error not yet handled, and is UNKNOWN when the log is missing or stale on a host where bssh is installed; handling an error needs a test that fails without the fix | verified |
| 11.5 | The old terminal-window scraping for failed commands is removed once 11.4 is verified: one source of truth for how bssh is used (harness: `tests/harness/row-11.5.sh`) | verified |
| 10.6 | The real router (read-only, root over ssh, no sftp) and the real Note 3 over adb appear in `bssh home` and can be listed and read; nothing on either changed afterwards | owner |
| 10.7 | The Redmi 10 as an ordinary member after the owner installs an ssh server app on it | owner |
