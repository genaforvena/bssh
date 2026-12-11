#!/bin/sh
# A bare `return` in a function returns the status of the last command; bssh
# returns 0. dash, bash --posix and busybox ash all print rc=1 here.
# Found by breaker 2026-12-11 at 3a5a81a.
f() { false; return; }
f
echo "rc=$?"
