#!/bin/sh
# Per-line wording here now agrees with dash (dash 0.5.12, one-machine
# network, 2026-12-18): a subscript in a ternary's arm words the error as the
# `:` the arm still wants, at any nesting. bssh parses `name[expr]` as bash's
# index while dash has no subscript and stops at the `[`, so the two reach
# the error differently but word it the same. Kept as the record of the
# measurements behind arithword.armLevel/inArmValue and because the script
# as a whole still differs: bssh ends the script at the first error while
# dash runs each subshell and continues (param-substitution-error-in-child.sh
# has the same cause), so under bssh only the first line shows.
#
#   echo $(( 1 ? x[1] : 4 ))
#     both: arithmetic expression: expecting ':': " 1 ? x[1] : 4 "
#   echo $(( 0 ? 1 : x[1] ))
#     both: arithmetic expression: expecting EOF: " 0 ? 1 : x[1] "
#   echo $(( x[1] ? 2 ))    with no `:` anywhere
#     both: arithmetic expression: expecting EOF: " x[1] ? 2 "
#   echo $(( 1 ? y[1] ? 3 : 4 : 5 ))
#     both: arithmetic expression: expecting ':': " 1 ? y[1] ? 3 : 4 : 5 "
#   echo $(( (1 ? y[1] ? 3 : 4 : 5) ))
#     both: arithmetic expression: expecting ':': " (1 ? y[1] ? 3 : 4 : 5) "
#
# Wording is pinned by TestArithmParseErrorMatchesDash
# (internal/session/fatal_test.go); run each line on its own to see it:
#   dash -c '( echo $(( 1 ? y[1] ? 3 : 4 : 5 )) )'
#   bssh net -c '( echo $(( 1 ? y[1] ? 3 : 4 : 5 )) )'
( echo $(( 1 ? x[1] : 4 )) )
( echo $(( 0 ? 1 : x[1] )) )
( echo $(( x[1] ? 2 )) )
( echo $(( 1 ? y[1] ? 3 : 4 : 5 )) )
( echo $(( (1 ? y[1] ? 3 : 4 : 5) )) )
