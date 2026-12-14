#!/bin/sh
# A successful `exec` replaces the shell, so the EXIT trap does not run:
# `trap 'echo bye' EXIT` then `exec /bin/true` prints nothing in sh (dash),
# bash --posix and ash. bssh runs the trap after the exec'd program ends
# ("bye"), as if exec were an ordinary command. Measured 2026-12-13 on
# 86033ee; it predates the EXIT-trap-once fix (9ed2a47 shows the same).
# Still there at fc296c1 (2026-12-14) for an external program (`exec
# /bin/true`, `exec /bin/echo two`), but an `exec` of a builtin (`exec echo
# two`) is clean in bssh, as in dash.
#
#   sh exec-success-exit-trap.sh
#   bssh net exec-success-exit-trap.sh
trap 'echo bye' EXIT
exec /bin/true
