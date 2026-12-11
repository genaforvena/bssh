#!/bin/sh
# return/exit with a negative status: sh (dash) and ash reject the sign
# ("Illegal number: -1"), fatal with 2: a status is digits only. bssh
# (like bash --posix) parses it with strconv.Atoi and wraps it to 255.
# Found by breaker 2026-12-11 at HEAD 82667b3.
#
#   dash, ash:  return -1 is "Illegal number", the script dies with 2.
#   bash --posix, bssh: return -1 is status 255 and the script goes on;
#               exit -1 likewise exits 255.
#
# Cause: shellquirk/mvdan/interp/builtin.go, the "return" and "exit" cases
# use strconv.Atoi, which accepts a sign.
# Measured 2026-12-11. Compare with: sh return-negative.sh, then
# bssh net return-negative.sh.
( f() { return -1; }; f; echo "return-negative: $?" )
( exit -1 ); echo "exit-negative: $?"
echo still running
