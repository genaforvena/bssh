#!/bin/sh
# echo flags divergence: sh (dash) has no -e/-n/-E options at all, so it
# prints them as words: `echo -e "a\tb"` gives `-e a<TAB>b` and `echo -n x`
# gives `-n x`. bssh (mvdan interp, bash-like) eats leading -n/-e/-E flags
# and -e interprets backslash escapes: `a<TAB>b`, `x`, `y`, `q`.
# The design (rule 5) says bssh follows sh; the corpus compares against sh,
# so the flag handling stays a divergence until bssh stops parsing them.
echo -e "a\tb"
echo -n x
echo -n -e y
echo -ne "q\n"
echo -E "a\tb"
