#!/bin/sh
# A runtime arithmetic error before a later parse error in the same $(( )):
# dash parses and evaluates in one descent, so a division by zero it meets
# first is reported, while bssh parses the whole expression before evaluating
# and reports the later parse error. Both exit 2 with nothing on stdout, so
# only the stderr text differs. Found by breaker 2026-12-18 at HEAD 4be7359
# (dash 0.5.12, one-machine network); the file and line prefix is left off.
#
#   echo $(( 1/0 2 ))        dash: arithmetic expression: division by zero: " 1/0 2 "
#                            bssh: arithmetic expression: expecting EOF: " 1/0 2 "
#   echo $(( 1 % 0 2 ))      dash: division by zero
#                            bssh: expecting EOF
#   echo $(( (1/0) 2 ))      dash: division by zero
#                            bssh: expecting EOF
#   echo $(( 1/0 + ))       dash: division by zero
#                            bssh: expecting primary
#
# An error with no later parse error agrees in both (`i = 1/0`, `1 ? 1/0 : 2`,
# `0 ? 1 : 1/0`, `1 && 0 || 1/0`). Each case is in a subshell so dash reaches
# the rest; bssh ends at the first arithmetic parse error anyway
# (arith-parse-error-subshell.sh), so its later lines were measured one at a
# time.
#
#   dash arith-division-before-parse-error.sh
#   bssh net arith-division-before-parse-error.sh
( echo $(( 1/0 2 )) )
( echo $(( 1 % 0 2 )) )
( echo $(( (1/0) 2 )) )
( echo $(( 1/0 + )) )
