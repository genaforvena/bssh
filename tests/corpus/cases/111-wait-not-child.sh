#!/bin/sh
# wait on a pid that is not a child of this shell: sh and bash print a
# message and return 127, so the script carries on. Found by breaker
# 2026-12-11 at c3274f2; fixed in the wait builtin (it returned 1).
wait 999999
echo "after rc=$?"
