#!/bin/sh
# Binary arithmetic literals: dash reads `0b101` as 5 (base 2), busybox ash
# and bash --posix reject it (`value too great for base` in bash, `arithmetic
# syntax error` in ash) and exit nonzero. bssh follows dash (8837302), so it
# agrees with dash 0.5.12 and differs from the other two. Kept out of cases/
# because the references disagree, and because the two dashes do too: dash
# 0.5.13.5 (alpine) rejects `0b101` with `expecting EOF` and exits 2, where
# 0.5.12 prints 5 (row 2.1 in CI runs alpine's dash, so this case failed there).
#
#   sh arith-binary.sh
#   bssh net arith-binary.sh
#
# Measured 2026-12-12 at HEAD in alpine:latest and on the host: dash prints
# 5 4 5 21 3 -3 9 and exits 0; busybox ash exits 2 and bash --posix 1 on the
# first line.
y=0b101; echo $((y))
x="0b11"; echo $((x + 1))
echo $(( 0b101 ))
echo $(( 0b101 + 0x10 ))
echo $(( 0B11 ))
echo $(( -0b11 ))
echo $(( 010 + 0b1 ))
