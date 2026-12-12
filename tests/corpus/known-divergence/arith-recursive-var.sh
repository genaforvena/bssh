#!/bin/sh
# Arithmetic on a variable whose value is an expression: bash and bssh
# evaluate it recursively (`y='x+1'`, `$((y))` is 4), sh (dash) rejects it
# with `Illegal number: x+1` and exits 2. Another bash extension under
# design rule 5; see arith-bash-extensions.sh for `**` and `x++`.
#
# bssh: 4
# sh:   (Illegal number: x+1, exit 2)
x=3
y='x+1'
echo $((y))
