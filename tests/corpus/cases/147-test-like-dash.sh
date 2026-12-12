#!/bin/sh
# The three-word [ and test corners where dash is not a precedence grammar
# (src/bltin/test.c): a middle binary operator compares the outer words as
# plain operands, a word after -a is an operand even when it is -a itself,
# -a is never a unary test, and a leading ! is not toggled.
#   [ ! = x ]    dash: "!" = "x", false, 1
#   [ -n = x ]   dash: "-n" = "x", false, 1
#   [ -a -a x ]  dash: -a (-a x): the second -a is a non-empty word, 0
#   [ ! ! a = b ] dash: ! is not toggled, so the compare a = b is negated, 1
# `[ -a x ]` and `[ ! -a x ]` are not here: dash and busybox ash (the sh in the
# alpine test container) reject unary -a with "unexpected operator", 2, but
# bash --posix, the sanity run's reference, takes it as a non-empty test, 1/0.
# The dash answer is pinned in internal/session/exec_test.go instead.
[ ! = x ]
echo "not-eq-x: $?"
[ -n = x ]
echo "n-eq-x: $?"
[ -a -a x ]
echo "a-a-x: $?"
[ -o -a x ]
echo "o-a-x: $?"
[ ! ! a = b ]
echo "not-not: $?"
[ ! ! a = a ]
echo "not-not-eq: $?"
