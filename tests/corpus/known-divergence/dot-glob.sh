#!/bin/sh
# The `.*` glob includes `.` and `..` in dash and busybox ash, as POSIX says;
# bssh omits them (it matches bash, which leaves `.*` unexpanded when nothing
# else matches). The corpus compares against sh. Found by breaker 2026-12-11
# at 3a5a81a.
mkdir d
cd d || exit 1
printf '%s\n' .*
