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
| 1.2 | `bssh join` sets a member up as an ordinary user whose `sudo` **requires a password**: the user is prompted for it once per machine; a name that already exists in `/` is refused | landed |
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
| 4.3 | A machine that drops mid-session fails in bounded time and works again on return | landed |
| 4.4 | Recursive commands over `/` terminate | todo |
| 5.1 | Interactive use: line editing, history and completion are good enough for daily work | todo |
| 6.0a | The NFS file service for members without `sshfs` (macOS): a userspace NFS client can read, create, chmod and rename through it; a second mount is refused; it stops with the session | todo |
| 6.0b | A member that reports Darwin is served over that NFS service through the SSH tunnel and mounted with `mount_nfs`; no Linux-only command (`mountpoint`, `fusermount`) is run on it. Tested with a stand-in for the remote commands | todo |
| 6.1 | macOS 10.13 as a member: join, mount and run, with nothing installed there | owner |
