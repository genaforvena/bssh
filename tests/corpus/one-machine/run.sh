#!/bin/sh
# Row 2.1 against bssh on a one-machine network, nothing outside this
# checkout needed:
#
#   tests/corpus/one-machine/run.sh            # all cases
#   tests/corpus/one-machine/run.sh --only 07  # one case
#
# It builds bssh, runs tests/corpus/run.sh comparing sh with it on alpha.net,
# and cleans up. Exit 0 all cases pass, 1 a case failed, 2 setup failed.
set -u
here=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
corpus=${here%/one-machine}
root=${corpus%/tests/corpus}
tmp=$(mktemp -d "${TMPDIR:-/tmp}/bssh-one.XXXXXX") || exit 2
# No exec below: it would replace this shell and skip the EXIT trap.
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
(cd "$root" && go build -o "$tmp/bssh" ./cmd/bssh) || exit 2
HOME=$tmp BSSH_SKIP= "$corpus/run.sh" --bssh "$tmp/bssh $here/alpha.net" "$@"
