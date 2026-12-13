#!/bin/sh
# `set` with no arguments lists every set variable as NAME='value', one per
# line, sorted by name, so the output can be re-read with `.`; an unset
# variable is gone. This compares the part every sh agrees on: the names
# listed, their order, and a value with spaces quoted with single quotes.
# An empty value (dash `c=''`, bash `c=`) and a plain value (dash
# `b='plain'`, bash `b=plain`) are quoted differently by each reference, so
# they are not printed here; bssh follows dash. `set -` lists nothing.
a_set="x y"
b_set=plain
c_set=gone
unset c_set
set | grep '^[abc]_set=' | sed "s/=.*//" | tr '\n' ' '
echo
set | grep '^a_set='
echo "--"
set - | wc -l
