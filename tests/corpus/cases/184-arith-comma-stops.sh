#!/bin/sh
# A comma is no operator in dash: it stops at the comma and words the error
# by the innermost construct still waiting for something.
#   $(( 1 , 2 ))            dash: expecting EOF: " 1 , 2 "
#   $(( (1 , 2) ))          dash: expecting ')': " (1 , 2) "
#   $(( 1 ? 2 , 3 : 4 ))     dash: expecting ':': " 1 ? 2 , 3 : 4 "
#   $(( 1 ? 2 : 3 , 4 ))     dash: expecting EOF: " 1 ? 2 : 3 , 4 "
# The left side is evaluated first, so its own error wins:
#   $(( 1/0 , 2 ))          dash: division by zero: " 1/0 , 2 "
# Each exits 2 under dash, so run them one at a time.
echo $(( 1 , 2 ))
echo $(( (1 , 2) ))
echo $(( 1 ? 2 , 3 : 4 ))
echo $(( 1 ? 2 : 3 , 4 ))
echo $(( 1/0 , 2 ))
