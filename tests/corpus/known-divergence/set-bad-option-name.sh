#!/bin/sh
# `set -o badname` divergence: bssh, dash, bash --posix and POSIX make a
# special builtin's error fatal in a non-interactive shell, so the line
# after it does not run. busybox ash (the sh in the alpine test container)
# prints the error and carries on, printing `after`. The corpus compares
# against that sh, so this stays a divergence.
( set -o badname; echo after ) 2>/dev/null
echo done
