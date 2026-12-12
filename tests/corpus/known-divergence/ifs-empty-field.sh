#!/bin/sh
# Unquoted expansion with a non-space IFS keeps empty fields in sh.
#
# IFS=:; x="a::b:" splits into a, <empty>, b under dash 0.5.12 and
# `bash --posix`; a trailing separator makes no field. bssh drops the empty
# field: `[a][b]`. The empty field matters for `set -- $x` and for loops over
# data with empty columns (passwd-style records).
#
# bssh: [a][b]
# sh:   [a][][b]
IFS=:
x="a::b:"
for y in $x; do printf '[%s]' "$y"; done
echo
x=":a"
for y in $x; do printf '{%s}' "$y"; done
echo
