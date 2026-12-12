#!/bin/sh
# An integer literal outside the int64 range: dash, the reference sh,
# saturates it at the int64 bounds (9223372036854775808 ->
# 9223372036854775807, -9223372036854775808 -> -9223372036854775807, and
# 0x8000000000000000 the same); bssh wraps modulo 2^64, as busybox ash and
# bash --posix do. The same shows in a division that overflows:
# -9223372036854775808 / -1 is MAX in dash and MIN in the other three.
# Found by breaker 2026-12-12 at 8bbd752.
#
# bssh, ash and bash --posix:
#   -9223372036854775808
#   -9223372036854775808
#   -9223372036854775808
#   -9223372036854775808
# dash 0.5.13.5:
#   9223372036854775807
#   -9223372036854775807
#   9223372036854775807
#   9223372036854775807
echo $((9223372036854775808))
echo $((-9223372036854775808))
echo $((0x8000000000000000))
echo $((-9223372036854775808 / -1))
