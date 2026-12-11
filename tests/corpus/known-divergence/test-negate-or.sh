#!/bin/sh
# [ ! a = b -o c = c ] is true in sh (0) and bash --posix: the -o is the
# whole-expression operator once a negation is involved, and the negation
# of a false comparison is true. bssh parses the ! into the left operand of
# -o and returns 1. Found while fixing the four-argument [ panic.
[ ! a = b -o c = c ]
echo "bang-or=$?"
[ ! a = b ]
echo "bang-eq=$?"
