#!/bin/sh
# Arithmetic bssh accepts and dash rejects, found by breaker 2026-12-12 on
# 045c85d (dash 0.5.12). Each line is a separate `$(( ))`, and dash's error
# exits 2, so each one runs in its own subshell to reach the next.
#
# Re-measured 2026-12-14 at HEAD f2e32fe (dash 0.5.12):
#
#   $((1,2))       dash: expecting EOF: "1,2"      (2); bssh: the same (2)
#   $((a[1]))      dash: expecting EOF: "a[1]"     (2); bssh: the same (2)
#   $((a[0]=1))    dash: expecting EOF: "a[0]=1"   (2); bssh: the same (2)
#   $((x++))       dash: expecting primary: "x++"  (2); bssh: the same (2)
#   $((2**3))      dash: expecting primary: "2**3" (2); bssh: 8
#   $((++x)) $x    dash: 5 5; bssh: 5 5
#
# Only `**` still differs: bssh keeps bash's power operator. The rest match
# dash now and stay as the running record. Under design rule 5 (bssh follows
# sh) `**` stays a divergence until bssh rejects it or the reference is chosen.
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
