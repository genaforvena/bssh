#!/bin/sh
# A comma in a `?:` arm that is not taken, measured 2026-12-14 at HEAD
# b138c40 with dash 0.5.12. dash parses the whole arithmetic expression
# before evaluating it (see arith-lazy-branch.sh), so the comma is an error
# in an arm it never evaluates; bssh evaluates only the arm it takes and
# prints a value. The wording is the one a comma gets where dash stopped:
# the `)` of an open parenthesis, the `:` after a true arm, else the end.
#
#   $(( 0 ? 1, 2 : 3 ))        dash: expecting ':': " 0 ? 1, 2 : 3 "   (2)
#                             bssh: 3 (0)
#   $(( 0 ? (1, 2) : 3 ))      dash: expecting ')': " 0 ? (1, 2) : 3 " (2)
#                             bssh: 3 (0)
#   $(( 1 ? 2 : (3, 4) ))      dash: expecting ')': " 1 ? 2 : (3, 4) " (2)
#                             bssh: 2 (0)
#   $(( 1 ? 2 : 3 ? 4, 5 : 6 )) dash: expecting ':'                        (2)
#                             bssh: 2 (0)
#
# Each dash line exits 2, so run them one at a time to compare.
#
#   sh arith-skipped-branch-comma.sh
#   bssh net arith-skipped-branch-comma.sh
echo $(( 0 ? 1, 2 : 3 ))
echo $(( 0 ? (1, 2) : 3 ))
echo $(( 1 ? 2 : (3, 4) ))
echo $(( 1 ? 2 : 3 ? 4, 5 : 6 ))
