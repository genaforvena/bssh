#!/bin/sh
# Bash-only syntax is a syntax error in dash but runs in bssh at HEAD
# 6310d64: array assignment `a=(1 2 3)` (dash: Syntax error "(" unexpected,
# exit 2, nothing after runs), `[[ x == x ]]`, `((x++))` and `${a[1]}`.
# Under design rule 5 (bssh follows sh) this is a divergence until bssh
# rejects them or the reference is chosen.
#
# bssh: array=0 dbracket=0 idx=2 dparen=0
# sh:   (Syntax error "(" unexpected, exit 2)
a=(1 2 3)
echo "array=$?"
[[ x == x ]]
echo "dbracket=$?"
echo "idx=${a[1]}"
x=1
((x++))
echo "dparen=$?"
