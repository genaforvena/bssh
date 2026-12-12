#!/bin/sh
# An error inside $(( )) in a subshell: dash prints it, the subshell exits 2,
# and the script carries on; bssh ends the whole script with 2. Found by
# builder 2026-12-12 on 045c85d (dash 0.5.12). A runtime error, 1/0, is not
# fatal in either shell, and at top level dash is fatal too, so both agree
# there: only the parse error in a subshell differs.
#
#   dash: arithmetic expression: expecting primary: "1 +"   then `out 2`
#   bssh: same message                                      then nothing
#
#   sh arith-subshell-fatal.sh
#   bssh net arith-subshell-fatal.sh
echo start
( echo $((1 +)); echo in )
echo out $?
echo more
