#!/bin/sh
# `[ -t WORD ]` with a WORD that is not a number.
#
# Measured 2026-12-14 at HEAD 8deb634 (dash 0.5.12, busybox ash 1.38,
# bash --posix): dash and ash report `[: Illegal number: WORD` (or ash's
# `WORD: bad number`) with status 2; bash --posix and bssh answer 1, as if
# the descriptor were simply not a terminal. `[ -t 1 ]`, `[ -t -1 ]`,
# `[ -t 08 ]` and `[ -t +1 ]` are 1 in all four.
#
#   [ -t x ]    dash: [: Illegal number: x     (2)    bssh: 1
#   [ -t "" ]   dash: [: Illegal number:       (2)    bssh: 1
#   [ -t 1x ]   dash: [: Illegal number: 1x    (2)    bssh: 1
[ -t x ]
echo "x=$?"
[ -t "" ]
echo "empty=$?"
[ -t 1x ]
echo "1x=$?"
[ -t 1 ]
echo "one=$?"
[ -t 08 ]
echo "octal=$?"
