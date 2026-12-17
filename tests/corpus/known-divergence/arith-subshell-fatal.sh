#!/bin/sh
# An error inside $(( )) in a subshell: dash prints it, the subshell exits 2,
# and the script carries on; bssh ends the whole script with 2. Found by
# builder 2026-12-12 on 045c85d (dash 0.5.12).
#
# Both a parse error and a runtime `Illegal number` differ this way; a
# runtime 1/0 does not (dash and bssh both carry on). Measured 2026-12-17 at
# HEAD e3ae023, dash 0.5.12:
#   ( echo $((1 +)) )        dash: error, `out 2`, `more`;  bssh: error, stops
#   x=abc
#   ( echo $(( x[1] )) )     dash: Illegal number, `rc=2`, `after`; bssh: error, stops
#   ( echo $((1/0)) )        both: error, then the next line runs
# At top level dash is fatal too, so both agree there.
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
