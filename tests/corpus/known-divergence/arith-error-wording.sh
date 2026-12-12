#!/bin/sh
# An error in arithmetic, as dash words it. A bad literal:
#   arithmetic expression: expecting EOF: "08"
# a variable's value: dash's own `Illegal number: 08`; both exit 2.
# A syntax error inside the expression:
#   arithmetic expression: expecting primary: "1 +"
# Each line exits 2, so only the first runs: kept as a comparison of
# the wording, one error per script would be needed to see them all.
#
# Measured 2026-12-12 (dash 0.5.12).
echo $((08)); echo after
x=08; echo $((x)); echo after
echo $((1 +)); echo after
