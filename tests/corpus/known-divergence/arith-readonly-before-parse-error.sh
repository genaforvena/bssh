#!/bin/sh
# A read-only assignment target before a later parse error: dash reports the
# read-only error while bssh reports the parse error. Both exit 2, nothing on
# stdout. Measured 2026-12-18 at HEAD 4be7359 (dash 0.5.12, one-machine
# network); the file and line prefix is left off.
#
#   readonly i=5; echo $(( i = 1 2 ))    dash: i: is read only
#                                        bssh: arithmetic expression: expecting EOF: " i = 1 2 "
#   readonly i=5; echo $(( i += x[1] ))  dash: i: is read only
#                                        bssh: arithmetic expression: expecting EOF: " i += x[1] "
#
# Not every later parse error is shadowed: `i = (1 2)`, `i = @`, `i = 1 ? 2`
# and `i += 1 +` are the parse error in both, and a runtime error in the
# value (`i = 1/0`, `i = x[1]` with x=abc) is reported by both. Without the
# readonly i (`i=5`) `i = x[1]` is the parse error in both.
#
# bssh ends at the first parse error, so the second line's bssh output was
# measured on its own (( readonly i=5; echo $(( i += x[1] )) )).
#
#   dash arith-readonly-before-parse-error.sh
#   bssh net arith-readonly-before-parse-error.sh
( readonly i=5; echo $(( i = 1 2 )) )
( readonly i=5; echo $(( i += x[1] )) )
