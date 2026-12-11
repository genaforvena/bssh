#!/bin/sh
# kill %1 on a finished, un-waited job: sh (dash) says "No such process" and
# fails (1), and bssh now does too (the $! form is the case
# 103-kill-finished-job). bash --posix still succeeds (0), so this stays a
# divergence from the corpus's bash reference, not from sh.
sleep 0 &
sleep 1
kill %1 2>/dev/null; echo "job rc=$?"
wait 2>/dev/null
