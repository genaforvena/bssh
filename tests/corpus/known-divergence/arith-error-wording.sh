#!/bin/sh
# An error in arithmetic. bssh matches dash for a bad literal
#   arithmetic expression: expecting EOF: "08"
# and for a variable's value, dash's own `Illegal number: 08`; both exit 2.
# A syntax error still differs: dash says
#   arithmetic expression: expecting primary: "1 +"
# and bssh prints a bare parser error with no "arithmetic expression:"
# at all, "bssh:1:11: `+` must be followed by an expression". Both exit 2.
#
# Measured 2026-12-12 on 938f90e.
echo $((08)); echo after
x=08; echo $((x)); echo after
echo $((1 +)); echo after
