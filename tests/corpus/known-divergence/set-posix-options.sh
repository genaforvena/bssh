#!/bin/sh
# `set` options dash accepts: -b (notify), -v (verbose), -p (privileged),
# -m / -o monitor, and -o notify|privileged|nolog. bssh rejects every one
# with `set: Illegal option ...` and exits 2, so nothing after the first runs.
# dash returns 0 for each (monitor without a tty only warns).
# Same class as set-v-verbose.sh and set-edit-options.sh: a dash option bssh
# does not know. `set -v` would also echo each line read, which bssh cannot.
#
#   sh set-posix-options.sh
#   bssh net set-posix-options.sh
#
# Measured 2026-12-12 on cd024d1. Found by breaker.
set -b; echo "b=$?"
set -v; echo "v=$?"
set +v
set -p; echo "p=$?"
set -m; echo "m=$?"
set -o notify; echo "notify=$?"
set -o monitor; echo "monitor=$?"
set -o privileged; echo "privileged=$?"
set -o nolog; echo "nolog=$?"
echo end
