#!/bin/sh
# A non-numeric operand of a numeric test: sh says "[: Illegal number"
# ("test:" for the test builtin) and fails the test with 2, without
# abandoning the line; only the first bad operand of one expression is
# reported.
[ 1 -eq x ]
echo "rc=$?"
[ x -lt 2 ]
echo "rc=$?"
[ 1 -eq x -a 1 -eq y ]
echo "rc=$?"
[ 1 -eq 1 -o 1 -eq x ]
echo "rc=$?"
[ 1 -eq " 2" ]
echo "rc=$?"
test 1 -eq x
echo "rc=$?"
