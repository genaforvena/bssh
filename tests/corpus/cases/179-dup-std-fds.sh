#!/bin/sh
# `>&N` and `<&N` name descriptor 0, 1 or 2, and a std descriptor can be the
# source of a copy onto a higher one: `echo hi 2>&0` writes through stdin,
# `echo hi >&0` writes there, `exec 3>&1` then `echo via-3 >&3` works, and
# `exec 0<&1` makes 0 a copy of 1. dash and bash accept all of them; bssh
# said `unhandled >& arg: "0"`, `3: Bad file descriptor` and
# `unhandled <& arg: "1"` (2026-12-14, found by breaker).
#
# stdin is /dev/null under the corpus runner, so the
# `2>&0` and `>&0` writes fail as dash's do and are not silent: the file
# itself must not change. Only `via-3` and `x=` are on stdout.
echo hi 2>&0
echo hi >&0
exec 3>&1
echo via-3 >&3
exec 0<&1
read x
echo "x=$x"
