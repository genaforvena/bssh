# bssh

SSH to a network rather than a machine.

**Status: working, tracked row by row.** The binary has `bssh join`
(sets a machine up and creates `/<machine>` entries on every member) and a
session shell (`bssh NETWORK` or `bssh NETWORK SCRIPT [ARG...]`). What works is
tracked row by row in [docs/acceptance.md](docs/acceptance.md): the two-container
test harness, `/<machine>` during a session, a remote process resolving
`/<driver>` paths, `/<own name>` on every machine, one-machine scripting (`sh`
scripts, `cd`, redirects, wildcards, pipes, `test`), running a program on the
machine its path names, the shell behaviours around exit status, stdin and
Ctrl-C, interactive use in a real terminal, full-screen programs with resizing
on another member, the terminal after a program, a dropped machine or a killed
session, Mac members served over NFS through the SSH tunnel, offline members
left out of a session, running from a systemd unit, tmux inside an ssh login,
`bssh show` listing open sessions and the installed program's CI provenance are
verified. Open rows are in the table: many sessions at once is landed
(implemented and tested, awaiting the breaker); light members (router, phone), a
real macOS member and the owner's week wait on the owner and real hardware. Each tested
row has a harness under `tests/harness/`.
The design is in [docs/design.md](docs/design.md), how to use it day to day in
[docs/daily-use.md](docs/daily-use.md), and how the repository is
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

[docs/acceptance.md](docs/acceptance.md) is the honest list of what works.

Test machines are Docker containers (see [docs/operations.md](docs/operations.md)).
The harness checks are `tests/harness/row-N.N.sh`, and the shell corpus runs
without bssh via `sh tests/corpus/run.sh`.

Dedicated to the public domain under [CC0 1.0](LICENSE).
