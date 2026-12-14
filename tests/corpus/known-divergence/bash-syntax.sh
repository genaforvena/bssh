#!/bin/sh
# Bash-only syntax is a syntax error in dash but runs in bssh: array
# assignment `a=(1 2 3)` (dash: Syntax error "(" unexpected, exit 2, nothing
# after runs), `[[ x == x ]]` and `${a[1]}`. Under design rule 5 (bssh follows
# sh) this is a divergence until bssh rejects them or the reference is chosen.
#
# Re-measured 2026-12-14 at HEAD f2e32fe: bssh prints array=0 dbracket=0 idx=2
# and then stops at `((x++))` with "`+` must be followed by an expression",
# exit 2; dash stops at the array line, exit 2.
a=(1 2 3)
echo "array=$?"
[[ x == x ]]
echo "dbracket=$?"
echo "idx=${a[1]}"
x=1
((x++))
echo "dparen=$?"
