#!/bin/sh
# A shift count of 64 or more: sh (dash), busybox ash and bash --posix all
# mask the count to 6 bits on a 64-bit word, so `1<<64` is 1, `1<<65` is 2,
# `-1<<64` is -1 and `8>>64` is 8. bssh gives 0 for all of them (it
# saturates instead of masking). `1<<63` is the same in every shell.
#
#   sh arith-shift-overflow.sh
#   bssh net arith-shift-overflow.sh
#
# Measured 2026-12-12 on 4e53cc9.
echo $((1 << 64))
echo $((1 << 65))
echo $((-1 << 64))
echo $((8 >> 64))
