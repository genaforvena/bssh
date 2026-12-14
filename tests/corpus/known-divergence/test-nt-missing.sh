#!/bin/sh
# [ FILE1 -nt FILE2 ] when FILE2 does not exist.
#
# Measured 2026-12-14 at HEAD 8deb634 (dash 0.5.12, busybox ash 1.38,
# bash --posix 5.x), running in a directory with an existing `here`:
#
#   [ here -nt absent ]   dash 1   ash 1   bash --posix 0   bssh 0
#   [ absent -nt here ]   dash 1   ash 1   bash --posix 1   bssh 1
#   [ here -ot absent ]   dash 1   ash 1   bash --posix 1   bssh 1
#   [ absent -ot here ]   dash 1   ash 1   bash --posix 0   bssh 0
#
# POSIX test says -nt is true when FILE1 is newer, or when FILE1 exists and
# FILE2 does not; bssh (and bash --posix) follow that. dash and ash only
# compare mtimes, so a missing operand is false. bssh aims at sh (dash),
# so this is a divergence to decide, not a bssh bug: the design's rule 5
# reference is dash, but the POSIX wording is the one bash implements.
here=nt-here
touch "$here"
[ "$here" -nt absent ]
echo "newer-missing=$?"
[ absent -nt "$here" ]
echo "missing-newer=$?"
[ "$here" -ot absent ]
echo "older-missing=$?"
[ absent -ot "$here" ]
echo "missing-older=$?"
[ "$here" -ef absent ]
echo "same-missing=$?"
rm -f "$here"
