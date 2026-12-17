#!/bin/sh
# A compound assignment whose old value does not fit in int64: the two
# dashes disagree, so this cannot live in cases/ (row 2.1 runs alpine's).
# Split out of cases/208-arith-assign-old-value.sh on 2026-12-17 after CI
# 50181470396 failed row 2.1: the host's dash 0.5.12 says `Illegal number`
# and exits 2, alpine's 0.5.13 wraps the value and exits 0.
#
#   i=9223372036854775808; echo $(( i += 1 ))
#     dash 0.5.12: Illegal number: 9223372036854775808                (2)
#     dash 0.5.13: -9223372036854775808                               (0)
#   i=0x8000000000000000; echo $(( i += 1 ))
#     dash 0.5.12: Illegal number: 0x8000000000000000                 (2)
#     dash 0.5.13: -9223372036854775808                               (0)
#
# Measured 2026-12-17 (builder): host dash 0.5.12 and alpine:latest dash
# (0.5.13) on the same script. bssh follows 0.5.12 (arithmOldValue rejects a
# value outside int64); bash --posix wraps like 0.5.13.
#
#   dash arith-assign-old-value-overflow.sh
#   bssh net arith-assign-old-value-overflow.sh
i=9223372036854775808; ( echo $(( i += 1 )) )
i=0x8000000000000000; ( echo $(( i += 1 )) )
