#!/bin/sh
# Unquoted expansion with a non-space IFS keeps empty fields in sh
# (known-divergence/ifs-empty-field.sh, now here). IFS=: with x="a::b:"
# splits into a, <empty>, b: a trailing separator makes no field, but a
# lone separator makes one empty field. IFS=" :" treats a run of
# whitespace around one non-whitespace IFS character as one delimiter.
show() { for y in $x; do printf '[%s]' "$y"; done; echo; }
IFS=:
x="a::b:"
show
x=":a"
show
x=":"
show
x="::"
show
IFS=" :"
x="a : b"
show
x="a::b"
show
x=" : "
show
x="  a  b  "
show
IFS=,
x="a,,b"
show
