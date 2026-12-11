#!/bin/sh
# `read -p PROMPT`: bssh prints the prompt even when stdin is not a terminal;
# dash, bash --posix and busybox ash print nothing there and just read.
# Found by breaker 2026-12-11 at 3a5a81a.
read -p 'p: ' x <<EOF
val
EOF
echo "[$x]"
