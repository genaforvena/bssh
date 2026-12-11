#!/bin/sh
# kill %1 on a finished, un-waited job: sh (dash) says "No such process" and
# fails (1); bssh reports it as done and succeeds (0). The $! form is the
# case 103-kill-finished-job.
sleep 0 &
sleep 1
kill %1 2>/dev/null; echo "job rc=$?"
wait 2>/dev/null
