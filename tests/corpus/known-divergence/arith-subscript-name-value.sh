#!/bin/sh
# A name operand with a subscript or junk after it, whose value is not a
# number: dash converts the name's value before it reads the next token, so
# it is a fatal `Illegal number`, while bssh reports a parse error. Found by
# breaker 2026-12-17 (dash 0.5.12, bssh 62c1f8d).
#
#   x=abc; echo $(( x[1] ))
#     dash: Illegal number: abc                                  (2)
#     bssh: arithmetic expression: expecting EOF: " x[1] "       (2)
#
# Measured one probe at a time:
#   x=abc; echo $(( x[1] ))        dash Illegal number: abc
#   x=abc; echo $(( x 1 ))         dash Illegal number: abc
#   x=abc; echo $(( x[1] + 1 ))    dash Illegal number: abc
#   x=abc; echo $(( (x[1]) ))      dash Illegal number: abc
#   x=abc; echo $(( 1 + x[1] ))    dash Illegal number: abc
#   x=abc; echo $(( x[1]=2 ))      dash Illegal number: abc
#   x=abc; echo $(( x[1]++ ))      dash Illegal number: abc
#   x=abc; echo $(( x"1" ))        dash Illegal number: abc
#   x=abc; y="x[1]"; echo $(( $y ))  dash Illegal number: abc
#   x="abc 1"; echo $(( x[1] ))    dash Illegal number: abc 1
#   x=abc; echo $(( 0||x[1] ))     dash Illegal number: abc
#   x=abc; echo $(( 0 && x[1] ))   both expecting EOF (the untaken arm is parsed)
#   x=abc; echo $(( 1?2:x[1] ))    both expecting EOF
#   x=5;   echo $(( x[1] ))        both expecting EOF: " x[1] "
#   x=" "; echo $(( x[1] ))        both expecting EOF: " x[1] "
#   unset x; echo $(( x[1] ))      both expecting EOF: " x[1] "
#   x=abc; echo $(( x?1:2 ))       both Illegal number: abc
#
# dash's arithmetic lexer reads `name[...]` as one token and converts the
# name's value when it evaluates it; a plain operand (`x`, `1 + x`) already
# matches, so only the cases where text follows the name differ.
#
# Each line exits 2, so each runs in its own subshell under dash; bssh ends
# the whole script at the first arithmetic parse error, so only the first
# line is seen under it (the probes above were measured one at a time).
#
#   dash arith-subscript-name-value.sh
#   bssh net arith-subscript-name-value.sh
x=abc
( echo $(( x[1] )) )
( echo $(( x 1 )) )
( echo $(( (x[1]) )) )
( echo $(( x[1]=2 )) )
( echo $(( x"1" )) )
