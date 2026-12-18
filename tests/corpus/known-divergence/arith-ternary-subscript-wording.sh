#!/bin/sh
# A subscript in a ternary's condition is not dash's arithmetic at all (dash
# has no `name[expr]`), so it fails where it stands and dash words that
# failure with the token it wanted NEXT in the ternary: the `:`.
# bssh parses the subscript as bash's index and only then finds the
# expression bad, so it said expecting EOF. Fixed 2026-12-18 (HEAD 16bc4b7,
# dash 0.5.12, one-machine network): arithword asks whether the value was
# read inside the arm. What still differs is a ternary with a bad subscript
# and NO `:` at all in the line -- bssh's parser reports the missing `:`
# while dash stops at the `[` -- and a subscript in the FALSE arm, which
# dash also words at the condition's level:
#
#   echo $(( 1 ? x[1] : 4 ))
#     both: arithmetic expression: expecting ':': " 1 ? x[1] : 4 "
#   echo $(( 0 ? 1 : x[1] ))
#     dash: arithmetic expression: expecting EOF: " 0 ? 1 : x[1] "
#     bssh: arithmetic expression: expecting EOF: " 0 ? 1 : x[1] " (now the same)
#   echo $(( x[1] ? 2 ))    with no `:` anywhere
#     dash: arithmetic expression: expecting EOF: " x[1] ? 2 "
#     bssh: arithmetic expression: expecting ':': " x[1] ? 2 "
#
#   dash arith-ternary-subscript-wording.sh
#   bssh net arith-ternary-subscript-wording.sh
( echo $(( 1 ? x[1] : 4 )) )
( echo $(( 0 ? 1 : x[1] )) )
( echo $(( x[1] ? 2 )) )
