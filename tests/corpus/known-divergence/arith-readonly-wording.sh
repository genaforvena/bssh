#!/bin/sh
# Assigning to a readonly variable inside $(( )) words the error differently:
# dash prints just `i: is read only`, bssh wraps it as an arithmetic error and
# quotes the expression. Both exit 2 and abandon the command, so only the
# wording differs. Found by breaker 2026-12-17 (dash 0.5.12, bssh at HEAD
# 5a4ea05) while attacking the compound-assignment old value.
#
#   readonly i=5; echo $(( i = 1 ))
#     dash: one.sh: 1: i: is read only
#     bssh: one.sh: 1: arithmetic expression: i: is read only: " i = 1 "
#
# The same for every assignment operator (`+=`, `-=`, `*=`) and for an
# assignment nested in a larger expression (`1 + (i = 1)`, `x = i = 1`).
# Both exit 2, and inside a subshell both go on after it (`st=2`).
# A parse error in the same expression wins in both (`i = 1 +`), and an
# undeclared subscript after the assignment is a different, older gap
# (`i = x[1]`: dash still reports the readonly name, bssh the parse error).
#
#   dash arith-readonly-wording.sh
#   bssh net arith-readonly-wording.sh
readonly i=5
( echo $(( i = 1 )) )
( echo $(( i += 1 )) )
( echo $(( 1 + (i = 1) )) )
echo st=$?
