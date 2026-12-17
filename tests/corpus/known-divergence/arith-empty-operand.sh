#!/bin/sh
# An empty expansion where dash is still waiting for an operand: `$y` with y
# unset or empty expands to nothing, and dash parses the expanded text, so the
# operator before it has no right operand. Found by breaker 2026-12-17 at HEAD
# 1f2aebf (dash 0.5.12 on the host, 0.5.13.5 in alpine:latest).
#
#   echo $((1+$y))
#     dash: arithmetic expression: expecting primary: "1+"        (2)
#     bssh: 1                                                     (0)
#
# Measured one probe at a time, dash 0.5.12 and bssh:
#   echo $((1+$y))          dash "1+"       2; bssh 1        0
#   echo $((1 + $y))        dash " 1 +  "   2; bssh 1        0
#   echo $((2 * $y))        dash " 2 *  "   2; bssh 0        0
#   echo $((1 + $y * 2))    dash "1 +  * 2" 2; bssh 1       0
#   echo $(( (1 + $y) ))    dash " (1 + ) " 2; bssh 1       0
#   y=""; echo $(( 1 ? $y : 2 ))  dash " 1 ?  : 2 " 2; bssh 0  0
#   echo $((1+$y+2))        both 3         0
#   echo $((1*$y+2))        both 2         0
#   echo $(( $y + 1 ))      both 1         0
#   y=2; echo $(( 1 + $y ))  both 3         0
#
# Where the expansion is empty, bssh drops it from the expression and the
# operator is left with a missing operand that the mvdan parser reads as
# nothing (so `1+` is 1); dash keeps the operator and asks for the primary.
# When the next token is an operand (`1+$y+2`), both agree. In a script dash
# prints the error and exits 2 at top level (in a `( )` group it prints it and
# carries on); bssh prints a value and runs on.
#
# Re-run against sh:
#   dash arith-empty-operand.sh
#   bssh net arith-empty-operand.sh
echo $((1+$y))
echo $((1 + $y))
echo $((2 * $y))
echo $((1+2+$y))
echo $((1 + $y * 2))
echo $(( (1 + $y) ))
y=""; echo $(( 1 ? $y : 2 ))
echo $((1+$y+2))
echo $((1*$y+2))
echo $(( $y + 1 ))
y=2; echo $(( 1 + $y ))
