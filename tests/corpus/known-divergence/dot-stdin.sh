#!/bin/sh
# `. FILE` with FILE a here-document on stdin: bssh runs nothing, while
# dash, busybox ash and bash --posix run the text and keep its `return`.
#
#   sh dot-stdin.sh
#   bssh net dot-stdin.sh
#
# bssh: after=0 (nothing from the dotted text)
# sh:   sourced after=5
#
# With a pipe (`echo x | . /dev/stdin`) bssh reads nothing either and says
# `echo: I/O error` (after=0), while dash, ash and bash --posix run `x`
# (not found, after=127); the shell itself survives, as in cases/144.
# Measured 2026-12-14 at fc296c1; the here-document case at HEAD 1b60596.
. /dev/stdin <<E
echo sourced
return 5
E
echo "after=$?"
