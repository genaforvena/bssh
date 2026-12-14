#!/bin/sh
# A comma arithmetic expression is a parse error in dash, even inside a
# subshell, and the subshell's status is 2. The error is fatal to the
# subshell only, so the script goes on.
#   sh arith-comma-subshell.sh   -> rc1=2 rc2=2 rc3=2, nothing printed
# The comma stops the expression: the error is worded by the innermost
# construct waiting for something (expecting EOF / ')' / EOF).
( echo $(( 1 , 2 )) ); echo "rc1=$?"
( echo $(( (1 , 2) )) ); echo "rc2=$?"
( echo $(( x = 3, x + 1 )) ); echo "rc3=$?"
