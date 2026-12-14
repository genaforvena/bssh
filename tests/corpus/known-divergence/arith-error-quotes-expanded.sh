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
# A name with no assignment agrees (`zz @` is `" zz @ "` in both).
#
# The quoted text comes from arithmSource
# (shellquirk/mvdan/expand/arith.go), which slices the program's source
# between $(( and )): a source string, not the one dash builds by
# replacing expansions. bssh's own evaluation is right (arithmValue
# expands a value and lets the expression inside it be parsed); the text
# is the only thing that differs.
#
# Re-measured 2026-12-14 at 0c9147a: mostly, the wording differs where
# dash expanded further before it reported. dash expands every `$...` in
# the expansion first, even past the token it could not read: `1 @ $y` is
# `expecting EOF: " 1 @ 7 "` and `@ $y` is `expecting primary: " @ 7 "`,
# so a later `$(( 1/0 ))` or `${x:?boom}` wins over an earlier junk token
# and its side effects happen. bssh stops at the first error. Also seen
# there: an error inside a nested `$(( ))` (`1 @ $(( $y + ))`) is dash's
# inner error (`expecting primary: " 7 + "`) and bssh's outer one
# (`expecting EOF: " 1 @ $(( $y + )) "`), and a bad value
# (`y="1 + "; $(( 1 @ $y 2 ))`) is dash's `expecting EOF` and bssh's
# `expecting primary`.
#
# Only one probe is in the script: bssh ends the whole script at the first
# arithmetic parse error where dash ends just the subshell
# (arith-subshell-fatal.sh), so a second line never runs under bssh.
#
#   dash arith-error-quotes-expanded.sh
#   bssh net arith-error-quotes-expanded.sh
y=7
( echo $(( 1 + $y @ )) )
echo never
