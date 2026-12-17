#!/bin/sh
# An arithmetic error in an expression held in a variable: a name with a
# subscript is no number to dash, so it says `Illegal number` with the
# value; bssh now says the same. Found by breaker 2026-12-17 (dash
# 0.5.12), and it was a known divergence until the parser wording was
# mapped (2026-12-17), so this is its regression test.
#
#   x="x[1] +"; echo $(( $x ))
#     dash and bssh: Illegal number: x[1] +                           (2)
#
# Also measured, matching: `x[1]`, `x[08]`, `x[1] + 1` are all dash's
# Illegal number, and `a[1 2]` is `expecting EOF: " a[1 2] "` in both
# (dash reads it as an expression there, because its subscript is not a
# number). Junk after a value (`1 2`, `1 @`, `1 )`, `1.5`), an unclosed
# parenthesis (`(1`), a token that starts no primary before any value
# (`@ 1`, `)`), the comma/subscript levels (`1 , 2 )`, `(1 =)`), and a
# call `f(1)` agree too.
#
# The probes came from scratch/breaker-parse/probes.txt (76 expressions,
# dash and bssh output side by side).
#
# It exits 2, so it runs in a subshell to let the script go on.
#
#   dash arith-dynamic-parse-wording.sh
#   bssh net arith-dynamic-parse-wording.sh
x="x[1] +"
( echo $(( $x )) )
