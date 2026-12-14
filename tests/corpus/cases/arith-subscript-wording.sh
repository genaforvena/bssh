#!/bin/sh
# Array subscripts: a reference-only divergence, kept out of cases/ because
# dash and busybox ash reject subscripts while bssh and bash --posix accept
# them (arith-dash-rejects.sh has the accepting side).
#
# Measured 2026-12-12 at HEAD ee31fca (dash 0.5.12, busybox ash 1.36,
# bash 5.2), bssh re-measured after the unset-subscript fix:
#   x=; echo $((x[1/0]))
#                     dash: arithmetic expression: expecting EOF: "x[1/0]" (2)
#                     ash:  arithmetic syntax error                       (2)
#                     bssh: arithmetic expression: division by zero:
#                           "x[1/0]"                                     (2)
#                     bash: 1/0: division by 0 (error token is "0")       (1)
#   echo $((x[1]))   dash: arithmetic expression: expecting EOF: "x[1]"  (2)
#                     bssh: 0                                           (0)
#   x=; echo ${x[1/0]}
#                     dash: Bad substitution                            (2)
#                     bssh: division by zero                            (2)
# The subscript is arithmetic: dash evaluates it as part of the whole
# expression and words an error there like any other, quoting the whole
# expression; bssh evaluates it on its own, so only the inner error is said.
# bash's error names the token, not the expression, and its status is 1.
x=
echo $((x[1/0]))
