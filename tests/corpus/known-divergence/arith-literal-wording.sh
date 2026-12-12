#!/bin/sh
# A bad arithmetic literal in $(( )): dash tokenizes a number only as far
# as its digits are valid, so `08` is `0` then `8` and it expects an
# operator, `arithmetic expression: expecting EOF: " 08 "`; a token that
# begins no primary, like `@`, is `expecting primary`. bssh says the same
# since this file was rewritten (see the README); the remaining difference
# is a parser error inside an expression, `$((1 +))`, where bssh prints a
# bare `bssh:1:11: ...` line and dash `expecting primary: "1 +"`. Both
# exit 2.
#
#   sh arith-literal-wording.sh
#   bssh net arith-literal-wording.sh
#
# Measured 2026-12-12 on 938f90e.
echo $(( 08 )); echo after
echo $(( @ )); echo after
echo $((1 +)); echo after
