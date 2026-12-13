#!/bin/sh
# A syntax error in a branch dash would not evaluate: dash parses the whole
# arithmetic expression before it evaluates any of it, so junk in the
# untaken side of `&&`, `||` or `?:` is still an error (exit 2). bssh
# short-circuits first and never parses that side, so it prints a value and
# exits 0. A runtime error there (`1/0`) is not an error in either shell,
# which is why this is about the parse, not about laziness itself.
#
#   $(( 0 && @ ))        dash: arithmetic expression: expecting primary: " 0 && @ "  (2)
#                        bssh: 0 (0)
#   $(( 1 || @ ))        dash: expecting primary  (2)   bssh: 1 (0)
#   $(( 0 ? @ : 2 ))     dash: expecting primary  (2)   bssh: 2 (0)
#   $(( 1 ? 1 : x[1] ))  dash: expecting EOF: " 1 ? 1 : x[1] "  (2)  bssh: 1 (0)
#   $(( 1 ? 1 : 1/0 ))   both: 1 (0), the untaken side is not evaluated
#
# Found by breaker 2026-12-13 at HEAD 00f9db1 (dash 0.5.12). Each line is a
# separate expansion; the first dash error ends the script, so run them one
# at a time to compare.
#
#   sh arith-lazy-branch.sh
#   bssh net arith-lazy-branch.sh
echo $(( 0 && @ ))
echo $(( 1 || @ ))
echo $(( 0 ? @ : 2 ))
echo $(( 1 ? 1 : x[1] ))
echo $(( 1 ? 1 : 1/0 ))
