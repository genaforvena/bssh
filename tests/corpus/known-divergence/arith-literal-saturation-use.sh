#!/bin/sh
# What a saturated literal is worth once used: dash clamps an out-of-range
# literal at the int64 bounds (arith-literal-saturation.sh), and every later
# operation works on that clamped value. bssh wraps the literal modulo 2^64
# instead (MIN for 0x8000000000000000), so each operation gives a different
# number. All exit 0, so the script runs through in both.
#
#   expression                     dash                    bssh
#   - -9223372036854775808          9223372036854775807     -9223372036854775808
#   9223372036854775808 - 1         9223372036854775806     9223372036854775807
#   9223372036854775808 + 1         -9223372036854775808    -9223372036854775807
#   0x8000000000000000 & 1          1                       0
#   0x8000000000000000 >> 1         4611686018427387903     -4611686018427387904
#   -9223372036854775808 % 3        -1                      -2
#
# Found by breaker 2026-12-13 at HEAD 1b9dadd (dash 0.5.12); the literal
# itself is the older arith-literal-saturation.sh, this is the operations on
# it. Both shells differ from each other on the literal, so this stays a
# divergence until the reference is chosen.
#
#   sh arith-literal-saturation-use.sh
#   bssh net arith-literal-saturation-use.sh
echo $(( - -9223372036854775808 ))
echo $(( 9223372036854775808 - 1 ))
echo $(( 9223372036854775808 + 1 ))
echo $(( 0x8000000000000000 & 1 ))
echo $(( 0x8000000000000000 >> 1 ))
echo $(( -9223372036854775808 % 3 ))
