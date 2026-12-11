#!/bin/sh
# `read -p PROMPT` prints the prompt only when stdin is a terminal; fed a
# here-document, it reads silently and prints the value alone, as sh does.
# Found by breaker 2026-12-11 at 3a5a81a.
read -p 'p: ' x <<EOF
val
EOF
echo "[$x]"
