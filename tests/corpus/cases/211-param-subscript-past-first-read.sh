#!/bin/sh
# A subscript that does not parse is dash's `Bad substitution` at any
# length. bssh gave dash's wording only while the expansion fit in the
# parser's first 1 KiB read: past that the buffer was refilled while the
# subscript was parsed and bssh kept the arithmetic parser's wording
# (`+` must be followed by an expression). Found by breaker 2026-12-18
# (dash 0.5.12, one-machine network); fixed 2026-12-18 by keeping the
# bytes a refill discards while a subscript is parsed, so the closing `}`
# can still be found. Both exit 2.
#
#   long=$(1000 times `1+`), eval "echo ${a[$long]}"
#     dash: 1: Bad substitution (2)
#     bssh (before): 1: `+` must be followed by an expression (2)
#   echo ${a[1+]}  (short)
#     both: 1: Bad substitution (2)
long=$(awk 'BEGIN { for (i = 0; i < 1000; i++) printf "1+" }')
( eval "echo \${a[$long]}" )
( eval "echo \${a[$long}" )
( eval 'echo ${a[1+]}' )
