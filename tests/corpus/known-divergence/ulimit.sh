#!/bin/sh
# `ulimit` is "unsupported builtin" in bssh (status 2), while dash, bash
# --posix and busybox ash print the limit and accept -n and -a.
# Found by breaker 2026-12-11 at 3a5a81a.
ulimit -n >/dev/null
echo "rc=$?"
