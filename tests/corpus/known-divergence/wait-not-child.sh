#!/bin/sh
# wait on a pid that is not a child of this shell: sh prints a message
# and returns 127, so the script carries on; bssh returns 1. Found by
# breaker 2026-12-11 at c3274f2 (dash and bash --posix agree on 127).
wait 999999
echo "after rc=$?"
