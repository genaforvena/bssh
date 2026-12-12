#!/bin/sh
# A variable's value in $(( )) is a number: a leading zero is octal, an
# expansion ($y) is still an expression, and an unset variable is 0.
# Only what every reference agrees on: for a value that is not a number at
# all (`y=x+1`, `y=abc`) or one read differently (`y=0b101`), dash says
# `Illegal number` and exits 2 while busybox ash and bash --posix read it
# as 0 (see known-divergence/arith-var-value-dash.sh).
y=5; echo $((y+1)) $((y*2))
y=" 12 "; echo $((y))
y="010"; echo $((y))
y="1+2"; echo $(( $y ))
unset y; echo $((y+1))
x=3; echo $((x+1))
