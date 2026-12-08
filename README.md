# bssh

SSH to a network rather than a machine.

**Status: nothing works yet.** `bssh` builds but only prints an error; the
network, `join` and the shell are not written. The design is in
[docs/design.md](docs/design.md), what has been built and tested row by row in
[docs/acceptance.md](docs/acceptance.md), and how the repository is built in
[docs/operations.md](docs/operations.md).

The idea: the machines you own show up as one tree, and you work in one shell.

```console
$ bssh home.net
$ ls /
... alpha beta
$ cd /beta/tmp
$ /alpha/home/me/build/tool input.wav     # runs on alpha, reads and writes on beta
$ uname -s                                # runs on beta, because you are standing there
```

What exists today besides the design: `cmd/bssh/main.go` (a stub), the
two-container test harness in `tests/harness/`, the shell-compatibility corpus
in `tests/corpus/`, and the checks and git hooks in `checks/` and `tools/`.

Dedicated to the public domain under [CC0 1.0](LICENSE).
