#!/bin/sh
# An arithmetic expansion error in a declaration assignment does not abandon
# the script in bssh: dash exits 2, bssh exits 1, and neither runs what
# follows. Found by breaker 2026-12-18 at HEAD a6c891e while attacking it
# (dash 0.5.12, one-machine alpha.net); the binary from before a6c891e does
# the same, so it is not that commit's regression, and no test covers it.
#
#   export y=$(( 1/0 ))
#     dash: one.sh: 1: arithmetic expression: division by zero: " 1/0 "   (2)
#     bssh: bssh: 1: arithmetic expression: division by zero: " 1/0 "     (1)
#
# The same for `readonly y=$(( 1/0 ))`, for `export y=$(( 1/0 )) z=2`, and for
# `local y=$(( 1/0 ))` or `export y=$(( 1/0 ))` inside a called function: dash
# ends the script with 2, bssh with 1. A plain assignment (`y=$(( 1/0 ))`)
# is 2 in both (fixed by a6c891e for its doubled line). Cause: the DeclClause
# path on an assignVal error sets r.exit.code = 1 and continues, where
# specialErr then keeps 1; the plain-assignment path discards and sets 2.
#
#   dash arith-decl-abandoned.sh
#   bssh net arith-decl-abandoned.sh
export y=$(( 1/0 ))
echo after
