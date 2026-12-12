#!/bin/sh
# `read -r` must keep backslashes; without -r they are removed.
#
# dash's read still eats a backslash even with -r (a long-standing dash bug,
# fixed in newer dash), while bash --posix and bssh (mvdan interp) keep it.
# Design rule 5 says bssh follows sh as the corpus defines it, and the
# corpus compares against `sh` (dash 0.5.12 here), so bssh differs. This is
# a divergence in the reference, not a bssh bug: it moves into cases/ when
# the corpus reference is a shell with the fixed read, or dash is upgraded.
# Found by breaker 2026-12-12 at HEAD 1a84dab.
#
# bssh: one=[a\b] x=[a\b] y=[c]
# sh:   one=[a]   x=[a]   y=[c]
printf 'a\\b\n' > r1
read -r line < r1
echo "one=[$line]"
printf 'a\\b c\n' > r2
read -r x y < r2
echo "x=[$x] y=[$y]"
