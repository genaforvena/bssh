#!/bin/sh
# Arithmetic bssh accepts and dash rejects, found by breaker 2026-12-12 on
# 045c85d (dash 0.5.12). Each line is a separate `$(( ))`, and dash's error
# exits 2, so each one runs in its own subshell to reach the next.
#
# Re-measured 2026-12-14 at HEAD 9281490 (dash 0.5.12):
#
#   $((1,2))       dash: expecting EOF: "1,2"      (2); bssh: the same (2)
#   $((a[1]))      dash: expecting EOF: "a[1]"     (2); bssh: the same (2)
#   $((a[0]=1))    dash: expecting EOF: "a[0]=1"   (2); bssh: the same (2)
#   $((x++))       dash: expecting primary: "x++"  (2); bssh: the same (2)
#   $((2**3))      dash: expecting primary: "2**3" (2); bssh: the same (2)
#   $((++x)) $x    dash: 5 5; bssh: 5 5
#
# Every line matches dash now; the script stays as the running record of the
# cases that were open when breaker wrote it (2026-12-12).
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
