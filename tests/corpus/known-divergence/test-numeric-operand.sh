#!/bin/sh
# `[` with a non-numeric operand: bssh returns 1 silently, while dash, bash
# --posix and busybox ash all return 2 with a message (dash "Illegal number",
# ash "bad number"). Found by breaker 2026-12-11 at 3a5a81a.
[ 1 -eq x ]
echo "rc=$?"
[ x -lt 2 ]
echo "rc=$?"
