#!/bin/sh
# `.` with no slash in the name searches PATH only. When the file is not
# found there, dash and busybox ash stop with "not found" and status 2 (a
# special builtin's error is fatal); bssh, like bash, falls back to the
# current directory and sources the file.
#
#   sh dot-exec-fallback.sh        # dash: ".: inc: not found", nothing, exit 2
#   bssh net dot-exec-fallback.sh  # bssh: v=set, exit 0
#
# Found by breaker 2026-12-11 on 04d104b.
printf 'v=set\n' > inc
PATH=/usr/bin:/bin
. inc
echo "v=$v"
rm -f inc
