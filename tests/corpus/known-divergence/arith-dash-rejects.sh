#!/bin/sh
# Arithmetic bssh accepts and dash rejects, found by breaker 2026-12-12 on
# 045c85d (dash 0.5.12). Each line is a separate `$(( ))`, and dash's error
# exits 2, so each one runs in its own subshell to reach the next.
#
#   dash: arithmetic expression: expecting EOF: "1,2"        (2)
#   bssh: the same (2) -- now kept as a running record
#   dash: arithmetic expression: expecting EOF: "a[1]"      (2)
#   bssh: 0
#   dash: arithmetic expression: expecting EOF: "a[0]=1"    (2)
#   bssh: 1
#   dash: arithmetic expression: expecting primary: "x++"   (2)
#   bssh: 5  (and x becomes 6)
#   dash: arithmetic expression: expecting primary: "2**3"  (2)
#   bssh: 8
#
# Pre-increment evaluates to the old value in dash (`++x` is 5) and the new
# one in bssh (6); post-increment, `**` and array subscripts are bash-only
# syntax bssh keeps. The comma now stops the expression as in dash. Under
# design rule 5 (bssh follows sh) the rest stay divergences until bssh
# rejects them or the reference is chosen.
#
#   sh arith-dash-rejects.sh
#   bssh net arith-dash-rejects.sh
x=5
( echo $((1,2)) )
( echo $((a[1])) )
( echo $((a[0]=1)) )
( echo $((x++)) )
( echo $((2**3)) )
echo $((++x)) $x
