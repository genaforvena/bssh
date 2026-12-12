#!/bin/sh
# echo flags divergence: sh (dash) has no -e/-n/-E options at all, so it
# prints them as words: `echo -e "a\tb"` gives `-e a<TAB>b` and `echo -n x`
# gives `-n x`. bssh (mvdan interp, bash-like) eats leading -n/-e/-E flags
# and -e interprets backslash escapes: `a<TAB>b`, `x`, `y`, `q`.
# The design (rule 5) says bssh follows sh; the corpus compares against sh,
# so the flag handling stays a divergence until bssh stops parsing them.
#
# Backslash escapes in the argument split the same way, measured 2026-12-12
# at HEAD 585ca9c with dash 0.5.12, alpine busybox ash and bash --posix:
#
#   echo "A\nB"    dash and ash: A<LF>B   bssh and bash: A\nB
#   echo -e "A\nB" dash and ash: -e A<LF>B   bssh: A<LF>B
#
# dash's echo always interprets \n \t \b \a \r \v \f \\ \0NNN \c \e; bssh
# only does with -e, and eats -e/-E/-n as flags. bash --posix agrees with
# bssh. So the corpus reference matters: against dash this is a
# divergence, against bash it is not.
echo -e "a\tb"
echo -n x
echo -n -e y
echo -ne "q\n"
echo -E "a\tb"
echo "A\nB"
