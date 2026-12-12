#!/bin/sh
# `set -v` (verbose: print each input line as it is read) is a POSIX option
# that dash supports; bssh at HEAD 6310d64 rejects it with
# `set: Illegal option -v` and exits 2. `set -b` (notify) is the other one
# dash accepts and bssh rejects; `set -m` is accepted by dash too.
#
# bssh: (set: Illegal option -v, exit 2, nothing after runs)
# sh:   before / echo verbose / verbose / set +v / after, exit 0
echo before
set -v
echo verbose
set +v
echo after
