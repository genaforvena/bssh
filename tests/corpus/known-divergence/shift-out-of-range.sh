#!/bin/sh
# shift past the last parameter: dash exits 2 with a message, bash --posix
# prints the error, sets $? to 1 and carries on; bssh exits 1 silently
# (the corpus compares against sh, which is dash in the test container).
# Found by breaker 2026-12-11 at c3274f2.
shift 5
echo "after rc=$?"
