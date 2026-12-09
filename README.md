# bssh

SSH to a network rather than a machine.

**Status: the network shell is being built.** The binary has `bssh join`
(sets a machine up and creates `/<machine>` entries on every member) and a
session shell (`bssh NETWORK` or `bssh NETWORK SCRIPT [ARG...]`). What works is
tracked row by row in [docs/acceptance.md](docs/acceptance.md): the two-container
test harness, `/<machine>` during a session, a remote process resolving
`/<driver>` paths, `/<own name>` on every machine, one-machine scripting (`sh`
scripts, `cd`, redirects, wildcards, pipes, `test`), running a program on the
machine its path names, the shell behaviours around exit status, stdin and
Ctrl-C, interactive use in a real terminal, and full-screen programs with
resizing on another member are verified; the rest is open (see the table),
including the terminal after a dropped machine or a killed session, and the
macOS NFS service. Harnesses for the open rows already exist under
`tests/harness/`, but a row counts only once it is verified.
The design is in [docs/design.md](docs/design.md) and how the repository is
built in [docs/operations.md](docs/operations.md).

The idea: the machines you own show up as one tree, and you work in one shell.

```console
$ bssh home.net
$ ls /
... alpha beta
$ cd /beta/tmp
$ /alpha/home/me/build/tool input.wav     # runs on alpha, reads and writes on beta
$ uname -s                                # runs on beta, because you are standing there
```


## Getting started

Install this checkout (it builds the last commit into `~/.local/bin`):

```console
$ tools/install.sh
```

Networks live in `~/.config/bssh` (`$BSSH_CONFIG_DIR` overrides that), one file
per network, `NAME.net`, one machine per line in lookup order (`Name user@host`,
or `Name local` for the machine you are on):

```
alpha me@alpha.example
beta local
```

Then:

```console
$ bssh networks               # the networks you have
$ bssh show alpha             # file, members, lookup order, which is local
$ bssh join alpha             # set every machine up (admin rights once per machine)
$ bssh alpha                  # open a shell
$ bssh alpha script.sh        # run a script or command on the network
```

Not yet: Mac members are not served until rows 6.0a/6.0b are verified, and
row 8.5 (the terminal echoes and edits normally after a program ends, a
machine drops or the session is killed) is not verified. Rows 8.1-8.4, 8.6
and 8.7 (a real terminal on another member, resizing, Ctrl-C and Ctrl-D
reaching the program, pipes and redirection getting no terminal, full-screen
programs on the driver, and a member without your terminal type) are.
[docs/acceptance.md](docs/acceptance.md) is the honest list of what works.

Test machines are Docker containers (see [docs/operations.md](docs/operations.md)).
The harness checks are `tests/harness/row-N.N.sh`, and the shell corpus runs
without bssh via `sh tests/corpus/run.sh`.

Dedicated to the public domain under [CC0 1.0](LICENSE).
