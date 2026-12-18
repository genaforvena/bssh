#!/bin/sh
# A subscript in a ternary's condition is not dash's arithmetic at all (dash
# has no `name[expr]`), so it fails where it stands and dash words that
# failure with the token it wanted NEXT in the ternary: the `:`.
# bssh parses the subscript as bash's index and only then finds the
# expression bad, so it says expecting EOF. Measured 2026-12-18 at HEAD
# 520d39b (dash 0.5.12, one-machine network):
#
#   echo $(( 1 ? x[1] : 4 ))
#     dash: arithmetic expression: expecting ':': " 1 ? x[1] : 4 "
#     bssh: arithmetic expression: expecting EOF: " 1 ? x[1] : 4 "
#   echo $(( 0 ? 1 : x[1] ))
#     both: expecting EOF (the false arm has nothing after it)
#
#   dash arith-ternary-subscript-wording.sh
#   bssh net arith-ternary-subscript-wording.sh
( echo $(( 1 ? x[1] : 4 )) )
( echo $(( 0 ? 1 : x[1] )) )
