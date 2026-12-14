#!/bin/sh
# A shift count of 64 or more: sh (dash), busybox ash and bash --posix all
# mask the count to the width of the word, so on a 64-bit word `1<<64` is 1,
# `1<<65` is 2, `-1<<64` is -1 and `8>>64` is 8. `1<<63` is the same in every
# shell. bssh saturated instead (0 for all of them, commit 433f223's
# parent); fixed 2026-12-14 by masking the count as dash's C intmax_t does.
#
#   sh 187-arith-shift-count.sh
#   bssh net 187-arith-shift-count.sh
echo $((1 << 64))
echo $((1 << 65))
echo $((-1 << 64))
echo $((8 >> 64))
