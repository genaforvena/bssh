#!/bin/sh
# Parameter expansions dash rejects with `Bad substitution` (exit 2) and
# bssh accepts, measured 2026-12-18 at HEAD a4fcdf0 (dash 0.5.12,
# one-machine network). ${a[1]}-style subscripts are already in
# param-subscript-bad-substitution.sh; these are the other words:
#
#   ${x:-${a[1]}}   dash: Bad substitution (2), nothing printed
#                   bssh: prints an empty line (0) -- the subscript inside a
#                   default value is evaluated, not rejected
#   ${#x[1]}        dash: Bad substitution (2)
#                   bssh: prints 0 (0) -- the [1] is read as an index on x
#   ${!x*}          dash: Bad substitution (2)
#                   bssh: prints nothing (0) -- bash's names-by-prefix list
#
# ${!x} and ${x@Q} are a separate class (bssh's own bash-style message or
# value): param-bad-substitution.sh records them.
#
#   dash param-bad-substitution-nested.sh
#   bssh net param-bad-substitution-nested.sh
( echo ${x:-${a[1]}} )
( echo ${#x[1]} )
( echo ${!x*} )
