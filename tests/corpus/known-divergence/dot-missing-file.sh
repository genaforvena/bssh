#!/bin/sh
# `.` on a missing file: a special builtin's error is fatal, so dash and
# busybox ash exit 2 with a message (bash --posix exits 1). bssh prints
# `source: open ...: no such file or directory` and exits 1.
# Found by breaker 2026-12-11 at 3a5a81a.
. /nonexistent_xyz.sh
echo after
