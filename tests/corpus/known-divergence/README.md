# Known divergences from `sh` under bssh

Scripts here are **not** run by `run.sh`: each one behaves differently under
bssh than under at least one of the reference shells, and is a reproducing
command for a shell bug, kept so the evidence stays in the repository until it
is fixed. Move one into `cases/` once bssh matches the reference. Not every one
is a bssh failure: `shift-out-of-range.sh` matches dash, and for
`set-bad-option-name.sh` it is the alpine container's busybox ash that differs.
`kill-job-status.sh` is the one where dash agrees with bssh (status 2) and
`bash --posix` does not (status 1); `wait-job-status.sh` is the same split for
`wait %job` (dash and bssh 2, bash 127). `interleaved-stdout-stderr.sh` only diverges
when a program bssh starts writes to stderr and the interpreter writes to
stdout, and the two share one descriptor (`>&1`); bssh's own builtin writes
keep their order.


The reference matters: on alpine (busybox ash, the row 2.1 shell) several of
these scripts actually match bssh: `ansi-quote.sh`, `arith-bash-extensions.sh`,
`echo-flags.sh`, `kill-args-status.sh`, `kill-job-status.sh`,
`kill-option-status.sh` and `param-substring.sh` at the last check; they
diverge from dash, the shell on the development host. Compare against the
shell you mean, and re-check it, before moving one: `sh-c-positional-params.sh`
matched both references and is now the case `sh-c-positional-params`.

Run one against a one-machine network:

    tests/corpus/run.sh --only 23-redirect-fd   # after copying it into cases/

or directly, comparing `sh FILE` with `bssh net FILE`.
