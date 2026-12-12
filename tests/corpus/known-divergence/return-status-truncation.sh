#!/bin/sh
# A function's `return N` keeps N whole in dash and is truncated to 8 bits
# in bssh (300 -> 44, 256 and 65536 -> 0, 65537 -> 1); ash and bash --posix
# truncate the same way. `exit` is truncated by every shell (300 -> 44), so
# only `return` differs.
# Found by breaker 2026-12-12 at 938f90e.
#
# bssh: st=44 st=0 st=0 st=1
# dash 0.5.13.5: st=300 st=256 st=65536 st=65537
# busybox ash 1.38 and bash --posix: st=44 st=0 st=0 st=1
f() { return 300; }
f
echo "st=$?"
g() { return 256; }
g
echo "st=$?"
h() { return 65536; }
h
echo "st=$?"
i() { return 65537; }
i
echo "st=$?"
