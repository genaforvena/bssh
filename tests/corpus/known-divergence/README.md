# Known divergences from `sh` under bssh

Scripts here are **not** run by `run.sh`: each one behaves differently under
bssh than under the reference `sh`, and is a reproducing command for a shell
bug, kept so the evidence stays in the repository until it is fixed. Move one
into `cases/` once bssh matches the reference. Not every one is a bssh
failure: `shift-out-of-range.sh` matches dash, and for
`set-bad-option-name.sh` it is the alpine container's busybox ash that differs.
`kill-job-status.sh` is the one where `bash --posix` agrees with bssh and `sh`
does not.

The reference matters: on alpine (busybox ash, the row 2.1 shell) several of
these scripts actually match bssh (`ansi-quote.sh`, `arith-bash-extensions.sh`,
`echo-flags.sh`, `param-substring.sh`); they diverge from dash, the shell on
the development host. Compare against the shell you mean before moving one.

Run one against a one-machine network:

    tests/corpus/run.sh --only 23-redirect-fd   # after copying it into cases/

or directly, comparing `sh FILE` with `bssh net FILE`.
