#!/bin/sh
# A function's `return N` is truncated to 8 bits in bssh (300 -> 44,
# 256 -> 0), like ash and bash --posix; dash keeps N whole. `exit` is
# truncated by every shell (300 -> 44), so only `return` differs.
# Found by breaker 2026-12-12 at 938f90e.
#
# bssh: st=44 st=0
# dash 0.5.13.5: st=300 st=256
# busybox ash 1.38 and bash --posix: st=44 st=0
f() { return 300; }
f
echo "st=$?"
g() { return 256; }
g
echo "st=$?"
