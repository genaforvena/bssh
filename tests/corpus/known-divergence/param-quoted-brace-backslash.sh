#!/bin/sh
# A backslash before `}` inside a double-quoted `${x:-word}` (and `-`, `:=`,
# `:+`, `:?`) keeps the brace escaped in bssh and is removed by dash.
#
# Measured 2026-12-14 at HEAD 4b9747d with dash 0.5.12 and bash --posix
# (both print `a}b`). Unquoted, `$x` set, and the pattern operators (`#`, `%`)
# all agree; only a quoted operand word differs.
#
#   sh param-quoted-brace-backslash.sh
#   bssh net param-quoted-brace-backslash.sh
#
# sh:   a}b / a}b / a}b / a}b
# bssh: a\}b / a\}b / a\}b / a\}b
#
# Found by breaker.
unset x
printf '%s\n' "${x:-a\}b}"
printf '%s\n' "${x-a\}b}"
printf '%s\n' "${x:=a\}b}"
x=1
printf '%s\n' "${x:+a\}b}"
