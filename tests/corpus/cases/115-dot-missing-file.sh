#!/bin/sh
# `.` on a missing file: a special builtin's error is fatal and, like
# dash and busybox ash, exits 2 with a message. bssh prints
# `source: open ...: no such file or directory` and exits 2.
# Found by breaker 2026-12-11 at 3a5a81a.
. /nonexistent_xyz.sh
echo after
