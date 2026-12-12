#!/bin/sh
# A number the shell cannot read in arithmetic: dash says
#   arithmetic expression: expecting EOF: "08"      (a literal)
#   Illegal number: 08                              (a variable's value)
# and exits 2. bssh says the bash wording for the literal
#   arithmetic expression: 08: value too great for base: "08"
# and, since 2f0f2a0, dash's own `Illegal number: 08` for the variable
# (both exit 2, so only the literal's message differs). A syntax error is
# worse: dash says
#   arithmetic expression: expecting primary: "1 +"
# and bssh prints a bare parser error with no "arithmetic expression:"
# at all, "bssh:1:11: `+` must be followed by an expression". Both exit 2.
echo $((08)); echo after
x=08; echo $((x)); echo after
echo $((1 +)); echo after
