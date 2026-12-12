#!/bin/sh
# `declare` and `typeset` are bash builtins: dash and busybox ash have no
# such command, so they say `declare: not found` with status 127 and the
# script carries on. bssh implements them (bash's variables, `-p`, `-f`,
# `-x` ...), and a bad option is `declare: invalid option "-Z"` with status
# 0 and not fatal where bash --posix says `-Z: invalid option`, a usage line
# and status 2.
#
#   sh declare-builtin.sh
#   bssh net declare-builtin.sh
#
# Measured 2026-12-12 at bd3282c.
declare -Z
echo st=$?
declare x=1
echo st=$? x=$x
typeset y=2
echo st=$? y=$y
