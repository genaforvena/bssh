#!/bin/sh
# [ ! a = b -o c = c ] is true in sh (0): ! negates one primary, the
# comparison a = b, and -o joins it with the next. bssh used to parse the
# ! into the left operand of -o and return 1. Covered by
# TestTestAndOrLikeSh in internal/session/exec_test.go.
[ ! a = b -o c = c ]
echo "bang-or=$?"
[ ! a = b ]
echo "bang-eq=$?"
