#!/bin/sh
# An arithmetic parse error after a parameter expansion: dash quotes the
# expression as it evaluated it (expansions replaced), bssh quotes the source
# text as written. Found by breaker 2026-12-14 at HEAD 139571c (dash 0.5.12).
#
#   y=7; echo $(( 1 + $y @ ))
#     dash: arithmetic expression: expecting EOF: " 1 + 7 @ "
#     bssh: arithmetic expression: expecting EOF: " 1 + $y @ "
#   also measured, one probe at a time:
#   y=7; echo $(( ${y} @ ))         dash " 7 @ "       bssh " ${y} @ "
#   y=7; echo $(( x[$y] @ ))        dash " x[7] @ "    bssh " x[$y] @ "
#   y=7; echo $(( x[$(echo 3)] @ )) dash " x[3] @ "    bssh " x[$(echo 3)] @ "
#   y=7; echo $(( 1 + $((y)) ))     both 8 (no error)
#
# Both exit 2 and both name the same line: only the quoted text differs.
# A name with no assignment agrees (`zz @` is `" zz @ "` in both). The cause
# is arithmSource (shellquirk/mvdan/expand/arith.go), which slices the
# program's source between $(( and )) instead of the string dash builds
# while evaluating. Only one probe is in the script: bssh ends the whole
# script at the first arithmetic parse error where dash ends just the
# subshell (arith-subshell-fatal.sh), so a second line never runs under bssh.
#
#   dash arith-error-quotes-expanded.sh
#   bssh net arith-error-quotes-expanded.sh
y=7
( echo $(( 1 + $y @ )) )
echo never
