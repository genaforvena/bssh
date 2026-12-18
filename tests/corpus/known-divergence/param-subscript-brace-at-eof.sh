#!/bin/sh
# A subscript still open when the expansion's `}` arrives, with nothing after
# it: dash has no subscript, so it takes that `}` as the expansion's closing
# brace and rejects the expansion whole with `Bad substitution`; bssh parses
# the subscript as bash's index, so the `}` closes nothing it is inside, and
# says `Syntax error: Missing '}'`. Both exit 2, nothing on stdout; only the
# stderr text differs. Found by breaker 2026-12-18 at HEAD 16bc4b7 (dash
# 0.5.12, one-machine network); the same at HEAD~1, so not 16bc4b7's.
#
#   eval "echo \${a[1}"    dash: 1: eval: Bad substitution
#                         bssh: 1: eval: Syntax error: Missing '}'
#   eval "echo \${a[}"     dash: 1: eval: Bad substitution
#                         bssh: 1: eval: Syntax error: Missing '}'
#   eval "echo \${a[1+}"   dash: 1: eval: Bad substitution
#                         bssh: 1: eval: Syntax error: Missing '}'
#
# It depends on what follows the `}`: `echo ${a[1} ` and `echo ${a[1}` plus a
# newline are `Bad substitution` in both shells, and only when the `}` is the
# last byte bssh says `Missing '}'`. Each line runs in a subshell: a syntax
# error is fatal, so unwrapped cases would hide each other.
#
#   dash param-subscript-brace-at-eof.sh
#   bssh net param-subscript-brace-at-eof.sh
( eval "echo \${a[1}" )
( eval "echo \${a[}" )
( eval "echo \${a[1+}" )
