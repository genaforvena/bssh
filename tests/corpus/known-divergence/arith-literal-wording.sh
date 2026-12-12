#!/bin/sh
# A bad arithmetic literal in $(( )): dash tokenizes a number only as far
# as its digits are valid, so `08` is `0` then `8` and it expects an
# operator, `arithmetic expression: expecting EOF: " 08 "`; a token that
# begins no primary, like `@`, is `expecting primary`. A parser error
# inside an expression, `$((1 +))`, is `expecting primary: "1 +"`. Each
# line exits 2, so only the first runs.
#
#   sh 140-arith-literal-wording.sh
#   bssh net 140-arith-literal-wording.sh
#
# Measured 2026-12-12 on 938f90e, re-checked after the wording fix.
echo $(( 08 )); echo after
echo $(( @ )); echo after
echo $((1 +)); echo after
