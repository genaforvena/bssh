#!/bin/sh
# `**` is two stars: dash's lexer has no power operator, so `2**10` is
# `2 * *10`, `expecting primary: "2**10"`, exit 2. bssh had a `**` token
# (bash rules) and printed 1024; fixed 2026-12-14 at a6195b0.
#
#   sh 188-arith-power.sh
#   bssh net 188-arith-power.sh
echo $((2**10))
