#!/bin/sh
# One arithmetic error in an expression held in a variable where bssh and
# dash still disagree. Found by breaker 2026-12-17 (dash 0.5.12).
#
#   x="x[1] +"; echo $(( $x ))
#     dash: Illegal number: x[1] +                                  (2)
#     bssh: arithmetic expression: expecting EOF: " x[1] + "       (2)
#
# dash reads the value of $x as a number, and `x[1] +` is none, so it says
# so; any name with a subscript is no number to it (`x[1]`, `x[08]`,
# `x[1] + 1` alike). bssh parses it as an expression and words the
# parser's error. `a[1 2]` agrees: dash reads it as an expression there
# (`expecting EOF: " a[1 2] "`), because its subscript is not a number.
#
# The other probes in these families now agree, worded like dash: junk
# after a value (`1 2`, `1 @`, `1 )`, `1.5`), an unclosed parenthesis
# (`(1`), a token that starts no primary before any value (`@ 1`, `)`),
# the comma/subscript levels (`1 , 2 )`, `(1 =)`), and a call `f(1)`.
# Measured one probe at a time, dash 0.5.12 against bssh.
#
# The source texts come from scratch/breaker-parse/probes.txt (76
# expressions, dash and bssh output side by side).
#
# It exits 2, so it runs in a subshell to let the script go on.
#
#   dash arith-dynamic-parse-wording.sh
#   bssh net arith-dynamic-parse-wording.sh
x="x[1] +"
( echo $(( $x )) )
