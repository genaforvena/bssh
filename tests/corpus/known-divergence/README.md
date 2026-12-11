# Known divergences from `sh` under bssh

Scripts here are **not** run by `run.sh`: each one behaves differently under
bssh than under at least one of the reference shells, and is a reproducing
command for a shell bug, kept so the evidence stays in the repository until it
is fixed. Move one into `cases/` once bssh matches the reference. Not every one
is a bssh failure: `shift-out-of-range.sh` matches dash, and for
`set-bad-option-name.sh` it is the alpine container's busybox ash that differs.
`kill-job-status.sh` is the one where `bash --posix` agrees with bssh and `sh`
does not. `interleaved-stdout-stderr.sh` only diverges when a program bssh
starts writes to stderr and the interpreter writes to stdout, and the two
share one descriptor (`>&1`); bssh's own builtin writes keep their order.
`signal-own-pid.sh` is about a signal sent to the shell's own `$$`: sh runs a
trap or dies with 128+n, bssh ignores it while a foreground command runs.

The reference matters: on alpine (busybox ash, the row 2.1 shell) ten of these
scripts actually match bssh: `ansi-quote.sh`, `arith-bash-extensions.sh`,
`dot-exec-fallback.sh`, `echo-flags.sh`, `interleaved-stdout-stderr.sh`,
`kill-args-status.sh`, `kill-job-status.sh`, `kill-option-status.sh`,
`param-substring.sh` and `sh-c-positional-params.sh`; they diverge from dash,
the shell on the development host. Compare against the shell you mean before
moving one.

Run one against a one-machine network:

    tests/corpus/run.sh --only 23-redirect-fd   # after copying it into cases/

or directly, comparing `sh FILE` with `bssh net FILE`.
