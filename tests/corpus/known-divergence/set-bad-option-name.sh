#!/bin/sh
# `set -o badname` divergence: bssh, dash, bash --posix and POSIX make a
# special builtin's error fatal in a non-interactive shell, so `echo after`
# in the subshell does not run. busybox ash, the sh in the alpine test
# container and the row 2.1 reference, prints the error and carries on,
# printing `after`. The corpus compares against that sh, so this stays a
# divergence; bssh's fatal exit status is pinned in
# internal/session/fatal_test.go ("set -o badname").
( set -o badname; echo after ) 2>/dev/null
echo done
