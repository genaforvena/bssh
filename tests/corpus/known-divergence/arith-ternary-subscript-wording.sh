#!/bin/sh
# A subscript in a ternary's condition is not dash's arithmetic at all (dash
# has no `name[expr]`), so it fails where it stands and dash words that
# failure with the token it wanted NEXT in the ternary: the `:`.
# bssh parses the subscript as bash's index and only then finds the
# expression bad, so it said expecting EOF. Fixed 2026-12-18 (HEAD 16bc4b7,
# dash 0.5.12, one-machine network): arithword asks whether the value was
# read inside the arm. What still differs is a subscript inside the TRUE arm
# of an OUTER ternary when an inner `?` follows it (the arm's level is found
# but the inner ternary's is taken), and a `?` with no `:` at all, where
# bssh's parser reports the missing `:` while dash words what est() wanted:
#
#   echo $(( 1 ? y[1] ? 3 : 4 : 5 ))
#     dash: arithmetic expression: expecting ':': " 1 ? y[1] ? 3 : 4 : 5 "
#     bssh: arithmetic expression: expecting EOF: " 1 ? y[1] ? 3 : 4 : 5 "
#   echo $(( (1 ? y[1] ? 3 : 4 : 5) ))
#     dash: expecting ':'; bssh: expecting ')' (the same case in parentheses)
#   echo $(( x[1] ? 2 ))    with no `:` anywhere
#     both: arithmetic expression: expecting EOF: " x[1] ? 2 "
#
# bssh ends the script at the first error (param-substitution-error-in-child.sh
# has the same cause), so under bssh only the first line shows: run each line
# on its own to see its wording.
#   dash arith-ternary-subscript-wording.sh
#   bssh net arith-ternary-subscript-wording.sh
( echo $(( 1 ? x[1] : 4 )) )
( echo $(( 0 ? 1 : x[1] )) )
( echo $(( x[1] ? 2 )) )
( echo $(( 1 ? y[1] ? 3 : 4 : 5 )) )
( echo $(( (1 ? y[1] ? 3 : 4 : 5) )) )
