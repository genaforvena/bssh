#!/bin/sh
# kill %1 on a live background job: dash does not kill it, says "No such
# process" and returns 1; bssh kills it and returns 0. bash --posix agrees
# with bssh here. Related: kill-jobspec-setu.sh (bssh already matches dash
# for kill %99) and cases/103-kill-finished-job.sh (the $! form, landed).
#
#   sh kill-live-job-status.sh
#   bssh net kill-live-job-status.sh
#
# Measured 2026-12-12 on bf0948d, 3 runs each, stable. Found by breaker.
sleep 1 &
kill %1 2>/dev/null; echo "killpct=$?"
wait 2>/dev/null
echo waited
