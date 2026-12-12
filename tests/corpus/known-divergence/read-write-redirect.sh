#!/bin/sh
# `<>` on a descriptor: `0<>file` (or a bare `<>file`) opens for reading and
# writing. sh (dash) and busybox ash accept it; bssh at HEAD rejects a `<>`
# without an explicit descriptor number with `unhandled redirect op: <>`,
# status 1 -- though `exec 3<>file` works.
#
#   sh read-write-redirect.sh
#   bssh net read-write-redirect.sh
#
# Measured 2026-12-12 on 4e53cc9. Related: fd-dup-to-std.sh, closed-fd-writes.sh.
echo hi > rw.txt
cat 0<>rw.txt
echo "st=$?"
rm -f rw.txt
