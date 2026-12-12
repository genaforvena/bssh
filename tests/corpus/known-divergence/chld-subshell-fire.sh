#!/bin/sh
# A CHLD trap for a subshell: sh (dash) fires the trap when a `( ... )`
# subshell ends, even when it runs only builtins -- `(true)`, `(sleep 0.05)`,
# a command substitution `x=$(true)` and a pipeline each print `chld` before
# the next statement. bssh fires it only when a real external child is
# reaped through its own job table: `sh -c true` and a background job print
# `chld` too, the subshell cases print nothing. bash --posix and busybox ash
# fire it for all of them. cases/132-trap-chld-foreground.sh covers the
# status of a foreground external child, not this.
#
#   sh chld-subshell-fire.sh
#   bssh net chld-subshell-fire.sh
#
# Measured 2026-12-12 on 4e53cc9.
trap 'echo chld' CHLD
(true); echo one
(sleep 0.02); echo two
x=$(true); echo three
true | true; echo four
sh -c true; echo five
