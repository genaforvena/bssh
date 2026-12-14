# Row 2.1 corpus: sh versus bssh

`run.sh` runs every `cases/NAME.sh` twice, once under `sh` and once under a
second shell, in two separate directories, then compares stdout and exit status
byte for byte. Stderr is shown only when a case fails.

- Corpus sanity (no bssh needed): `tests/corpus/run.sh` compares `sh` with
  `bash --posix`. A failure here means the case is not portable, not that bssh
  is wrong.
- Against bssh, on a one-machine network: `tests/corpus/run.sh --bssh 'bssh net'`.
  The command is split by the shell and gets the case script path as its last
  argument, like `bssh net FILE`.
- `--only NAME` runs one case; `--keep` keeps the work directory; `-h` prints usage.

Optional per case: `cases/NAME.stdin` is fed to both runs, `cases/NAME.setup` runs
in each side's directory before its shell, and `cases/NAME.no-sanity` skips the
case in the sanity run only: use it when `bash --posix` disagrees with dash on
purpose (the case header says how). It still runs against bssh with `--bssh`.

A case must be deterministic: no absolute paths, hostnames, dates, `$$`, or
directory-listing order. Under the design's rule 5, bssh on a one-machine
network must give the same output and exit code as `sh`; a failing case is a
reproducing command for a builder bug.
