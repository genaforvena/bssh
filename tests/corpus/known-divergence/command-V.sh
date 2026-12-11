#!/bin/sh
# `command -V` (describe a command): bssh says `command: invalid option "-V"`
# and returns 2, while dash, bash --posix and busybox ash all print
# `echo is a shell builtin` and return 0. Found by breaker 2026-12-11 at 3a5a81a.
command -V echo
echo "rc=$?"
