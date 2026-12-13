#!/bin/sh
# After a wait collects a job, sh forgets it: the next background job gets
# the same %1, so the second `wait %1` returns the second job's status.
# dash, busybox ash and bash --posix all give rc=4; bssh at HEAD 5ee5428
# kept the waited job listed, numbered the new one %2, and `wait %1`
# returned the old 3.
#
#   sh 161-job-number-reuse.sh
#   bssh net 161-job-number-reuse.sh
#
# A sleep keeps the job alive past $!, so the table is the same in every shell.
(sleep 0.05; exit 3) & wait %1
(sleep 0.05; exit 4) & wait %1
echo "rc=$?"
