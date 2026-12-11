#!/bin/sh
# `.` on a missing file: a special builtin's error is fatal, so `after` is
# skipped, and it exits 2 with a message. The error is fatal in a subshell
# so the script itself still finishes with 0. The message and the 2 are
# pinned in internal/session/fatal_test.go ("dot missing"): dash says
# ".: cannot open ...", bssh "source: open ...: no such file or directory",
# bash --posix exits 1.
( . /nonexistent_xyz.sh; echo after ) 2>/dev/null
echo "dot done"
