#!/bin/sh
# Parse-error exit status and bad-trap status: dash and bash --posix both
# exit 2 on a script parse error; bssh exits 1. Verified 2026-12-10,
# 3 runs each, stable.
#   echo "unterminated   dash/bash exit 2; bssh exit 1
#   if true; then ...   dash/bash exit 2 (missing fi); bssh exit 1
# Bad trap signal: script continues in all three, but $? is 1 in dash/bash
# and 2 in bssh (trap 'x' BADUXYZ and trap 'x' 99 alike).
echo before
echo "unterminated
