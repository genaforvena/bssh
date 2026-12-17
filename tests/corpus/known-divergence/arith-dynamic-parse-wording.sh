#!/bin/sh
# A syntax error in an arithmetic expression held in a variable: dash words
# it as what its grammar expected, bssh as the mvdan parser's error in a
# different frame. Found by breaker 2026-12-17 (dash 0.5.12).
#
#   x="1 +"; echo $(( $x ))
#     dash: arithmetic expression: expecting primary: " 1 + "      (2)
#     bssh: arithmetic expression: 1 +: arithmetic syntax error
#           in expression: " 1 + "                                  (2)
#
# The expression is expanded from $x and parsed at run time by
# expander.arithmString (shellquirk/mvdan/expand/arith.go), which words a
# parse failure as `VALUE: arithmetic syntax error in expression`; dash
# parses the expanded text with its own grammar and words it as
# `expecting primary`, `expecting EOF` or `expecting ')'`, at the level
# est() was left at. The literal `$(( 1 + ))` is already worded as dash
# words it (arithmParseMessage in internal/session/session.go): only the
# dynamic path differs.
#
# Measured one probe at a time, dash 0.5.12 against bssh:
#   x="1 +"        dash expecting primary: " 1 + "     bssh the same (since 2026-12-17)
#   x="+"          dash expecting primary: " + "       bssh the same
#   x="1 2"        dash expecting EOF: " 1 2 "         bssh arithmetic syntax error in expression
#   x="1 @"        dash expecting EOF: " 1 @"          bssh the same
#   x="(1"         dash expecting ')': " (1 "         bssh the same
#   x="1 ?"        dash expecting primary: " 1 ? "     bssh the same
#   x="1 ? 2"      dash expecting ':': " 1 ? 2 "       bssh the same
#   x="1 + )"      dash expecting primary: " 1 + ) "   bssh the same
#   x="1 ="        dash expecting EOF: " 1 = "         bssh the same
#   x="(1 =)"      dash expecting ')': " (1 =) "       bssh the same
#   x="1 , )"      dash expecting EOF: " 1 , ) "       bssh the same
#   x="1 , :"      dash expecting EOF: " 1 , : "       bssh the same
#   x="1 + ("      dash expecting primary: " 1 + ( "   bssh the same
#   x="1 ? (2 : 3" dash expecting ')': " 1 ? (2 : 3 " bssh the same
#
# Both exit 2; only the wording after `arithmetic expression:` differs.
# The source texts above come from scratch/breaker-parse/probes.txt (79
# expressions, dash and bssh output side by side).
#
# Each line exits 2, so each runs in its own subshell to reach the next.
#
#   dash arith-dynamic-parse-wording.sh
#   bssh net arith-dynamic-parse-wording.sh
for x in "1 +" "1 2" "(1" "1 ? 2" "1 , :" "1 + ("; do
	( echo $(( $x )) )
done
