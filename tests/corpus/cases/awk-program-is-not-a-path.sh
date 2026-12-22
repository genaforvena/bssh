#!/bin/sh
# A program's text operand is not a path (usage class bb069999: the owner
# typed `awk "/MemTotal|MemFree/ {print}" FILE` in a shell). The quoted
# program arrives as one word starting with /; bssh must hand it to awk as the
# program, not read it as a machine name. The file operand after it is still
# checked, so the case also pins that a real file is left alone.
printf 'x\ny\nzz\n' > in.txt
awk "/x|y/ {print}" in.txt
echo "match=$?"
awk "/zz/ {print}" in.txt
echo "nomatch=$?"
awk "/x/ {print}" /no-such-file-xyz 2>&1
echo "missing=$?"
