#!/bin/sh
# `BASE#DIGITS` arithmetic literals: a bash/ksh extension that bssh evaluates
# and dash rejects. dash parses `2#101` as the number 2 followed by `#101`
# and stops with `arithmetic expression: expecting EOF: " 2#101 "`, exit 2,
# nothing on stdout. bssh prints the value. Design rule 5 says bssh follows
# sh, so this is a divergence until bssh rejects it or the reference is
# chosen.
#
#   sh arith-base-literal.sh
#   bssh net arith-base-literal.sh
#
# dash 0.5.12: every line exits 2, so only the first runs; run them one at a
# time. bssh at HEAD 52ed175: 5, 255, 35, 4031.
#
# A malformed base literal is not here: `2#102`, `1#5`, `0x`, `0xg` give
# the same message and both shells exit 2.
echo $(( 2#101 ))
echo $(( 16#ff ))
echo $(( 36#z ))
echo $(( 64#@_ ))
