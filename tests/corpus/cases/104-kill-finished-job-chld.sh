#!/bin/sh
# kill -CHLD (and -17, -s CHLD) of a finished, un-waited job: sh (dash) says
# "No such process" and fails (1), like every other signal; bssh used to
# succeed (0), because killJob skipped the error for CHLD (its default action
# is ignore). bash --posix also fails it, matching both. Found by breaker
# 2026-12-11 at HEAD 2d957bb, fixed in the same commit as the TERM case
# 103-kill-finished-job: every signal to a finished job fails.
sleep 0 &
p=$!
sleep 1
kill -CHLD "$p" 2>/dev/null; echo "chld rc=$?"
kill -17 "$p" 2>/dev/null; echo "n17 rc=$?"
kill -s CHLD "$p" 2>/dev/null; echo "schld rc=$?"
wait 2>/dev/null
