#!/bin/sh
# A subscript after a name is a parse error in $(( )): dash's arithmetic
# lexer has no `[` token, so `x[1]` is a name then junk its grammar cannot
# read as an operator, and bssh now rejects it the same way instead of
# evaluating it as bash does. A `[` after a value inside a parenthesis is
# worded against that `)`.
#
# Measured 2026-12-14 (dash 0.5.12 on the host, 0.5.13.5 in the row 2.1
# container, both the same here):
#   echo $((x[1]))    dash: arithmetic expression: expecting EOF: "x[1]"  (2)
#                     bssh: the same                                     (2)
#   echo $(((a[1])))  dash: arithmetic expression: expecting ')': "(a[1])" (2)
#                     bssh: the same                                     (2)
# ${x[1]} is a parameter expansion subscript, not arithmetic, and stays a
# separate divergence (dash: Bad substitution; bssh: evaluates it).
( echo $((x[1])) )
( echo $(((a[1]))) )
