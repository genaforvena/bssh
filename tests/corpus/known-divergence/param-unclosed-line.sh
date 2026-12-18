#!/bin/sh
# An unclosed ${...} at end of input: both shells say `Syntax error:
# Missing '}'` and exit 2, but dash names a later line for expansions that
# hold an operator. bssh names max(newlines, 1) in every case.
#
# Measured 2026-12-18 at HEAD 23e65ca (dash 0.5.12, one-machine alpha.net),
# file and line prefix kept, path shortened to l.sh:
#
#   a plain name, then k newlines:
#     `echo ${a`           k=0  dash: 1
#     `echo ${a\n`         k=1  dash: 1
#     `echo ${a\n\n`       k=2  dash: 2
#   an operator after the name, then k newlines:
#     `echo ${#a`          k=0  dash: 1   bssh: 1
#     `echo ${#a\n`        k=1  dash: 2   bssh: 1
#     `echo ${#a\n\n`      k=2  dash: 3   bssh: 2
#
#   same for ${!a, ${a:-x, ${a%x, ${a b, ${a[1 and ${a:1 (dash: k+1).
#   Not for `${a\n:-x\n`: dash says 2 there, so the rule depends on what
#   the scanner had read before the newline, not only on the form.
#
# Only the line differs; the wording and exit status agree. Each runs in a
# subshell through eval so the first fatal error does not hide the rest
# (eval keeps dash's line the same as a file).
#
#   dash param-unclosed-line.sh
#   bssh net param-unclosed-line.sh
for c in 'echo ${#a' 'echo ${a:-x' 'echo ${a%x'; do
	( eval "$c
" )
	echo "st=$?"
done
