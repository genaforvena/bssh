#!/bin/sh
# A subscript that does not parse is dash's `Bad substitution` (see
# param-subscript-bad-substitution.sh) at any length; bssh gives dash's
# wording only while the expansion fits in the parser's first 1 KiB read.
# Past that the buffer is refilled while the subscript is parsed, and bssh
# keeps the arithmetic parser's own wording instead of rescanning for the
# closing `}`. Found by breaker 2026-12-18 at HEAD 520d39b (dash 0.5.12,
# one-machine network).
#
#   long=$(1000 times `1+`), eval "echo ${a[$long]}"
#     dash: 1: Bad substitution (2)
#     bssh: 1: `+` must be followed by an expression (2)
#   echo ${a[1+]}  (short)
#     both: 1: Bad substitution (2)
#
# Cause, read in the source: subscriptErr (shellquirk/mvdan/syntax/
# parser.go) keeps the parser's wording when p.offs changed since the saved
# lexer state, because the saved byte offsets no longer map into the
# refilled buffer; a fix would rescan from an absolute offset.
#
#   dash param-subscript-buffer-refill.sh
#   bssh net param-subscript-buffer-refill.sh
long=$(awk 'BEGIN { for (i = 0; i < 1000; i++) printf "1+" }')
( eval "echo \${a[$long]}" )
( eval 'echo ${a[1+]}' )
