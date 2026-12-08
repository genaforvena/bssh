# bssh

SSH to a network rather than a machine.

**Status: nothing works yet.** The design is in [docs/design.md](docs/design.md) and progress,
row by row, in [docs/acceptance.md](docs/acceptance.md).

The idea: the machines you own show up as one tree, and you work in one shell.

```console
$ bssh home.net
$ ls /
... alpha beta
$ cd /beta/tmp
$ /alpha/home/me/build/tool input.wav     # runs on alpha, reads and writes on beta
$ uname -s                                # runs on beta, because you are standing there
```

Dedicated to the public domain under [CC0 1.0](LICENSE).
