# Known divergences from `sh` under bssh

Scripts here are **not** run by `run.sh`: each fails under bssh today and is a
reproducing command for a builder bug, kept so the evidence stays in the
repository until it is fixed. Move one into `cases/` once bssh matches `sh`.

Run one against a one-machine network:

    tests/corpus/run.sh --only 23-redirect-fd   # after copying it into cases/

or directly, comparing `sh FILE` with `bssh net FILE`.
