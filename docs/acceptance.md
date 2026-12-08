# Acceptance

The definition of done. `builder` moves a row to `landed` when the code and its automated test are
committed. Only `breaker` moves it to `verified`, after running the test and trying to break it.
Statuses: `todo`, `landed`, `verified`, `owner` (needs the owner, for example real hardware).
Machines in tests are Docker containers.

| ID | Behaviour | Status |
|---|---|---|
| 1.1 | A test harness starts two throwaway containers running sshd, and removes them afterwards, even on failure | verified |
| 1.2 | `bssh join` sets a machine up, asks for admin rights once, and refuses a name that already exists in `/` | verified |
| 1.3 | After join, `/<machine>` shows that machine's whole filesystem during a session | verified |
| 1.4 | A path inside `sh -c` or a script file resolves on a remote machine | verified |
| 1.5 | `/<own name>` works on every machine; what programs see there is documented | verified |
| 1.6 | During a session, a remote machine sees the driver at `/<driver>` (the reverse direction), as docs/design.md describes | verified |
| 2.1 | One-machine network: a corpus of scripts gives identical output and exit codes in `sh` and in bssh | verified |
| 2.2 | `cd`, redirects, wildcards, pipes and `test` work on network paths | verified |
| 3.1 | A path to a program runs it on that machine, with the current directory kept | todo |
| 3.2 | A bare name runs on the machine holding the current directory | todo |
| 3.3 | A missing bare name is looked up in network-file order; then `no command`, exit 127 | todo |
| 3.4 | bssh says where a command ran when it was not the current machine | todo |
| 3.5 | Exit status, stdin, stdout, stderr, odd filenames and Ctrl-C behave as they do locally | todo |
| 4.1 | Another user on a member cannot reach the file service | todo |
| 4.2 | Closing the session, or killing it, leaves no mounts, sockets or processes anywhere | todo |
| 4.3 | A machine that drops mid-session fails in bounded time and works again on return | todo |
| 4.4 | Recursive commands over `/` terminate | todo |
| 5.1 | Interactive use: line editing, history and completion are good enough for daily work | todo |
| 6.1 | macOS 10.13 as a member: join, mount and run, with nothing installed there | owner |
