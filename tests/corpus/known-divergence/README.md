# Known divergences from `sh` under bssh

Scripts here are **not** run by `run.sh`: each one behaves differently under
bssh than under the reference `sh`, and is a reproducing command for a shell
bug, kept so the evidence stays in the repository until it is fixed. Move one
into `cases/` once bssh matches the reference. Not every one is a bssh
failure: `shift-out-of-range.sh`, `trap-usr1-pipe.sh` and
`set-bad-option-name.sh` match dash, and for the last it is the alpine
container's busybox ash that differs (`trap-usr1-pipe.sh` matches both
references). `kill-job-status.sh` is the one where `bash --posix` agrees with
bssh and `sh` does not.

Run one against a one-machine network:

    tests/corpus/run.sh --only 23-redirect-fd   # after copying it into cases/

or directly, comparing `sh FILE` with `bssh net FILE`.
