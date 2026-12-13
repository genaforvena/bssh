#!/bin/sh
# jobs after wait, measured 2026-12-13 at HEAD ee09ec6 (dash 0.5.12),
# re-measured after 9c1cb93:
#
#   sleep 0.2 & sleep 0.2 &
#   wait %2
#   jobs
#   dash: [2] + Done / [1] + Done     bssh: [2] + Done / [1] + Running
#
# A waited job stays listed once as Done (ce643d4) and a new job takes the
# lowest free number (9c1cb93), both as in dash. What still differs: bssh
# lists the other finished job as Running, because a job's done channel
# closes after its process has exited and been recorded, while dash's wait
# has already reaped it by the time jobs runs. Breaker's DM #630.
#
#   sleep 0.1 & sleep 0.3 &
#   wait %1
#   sleep 0.1 &
#   jobs
#   dash: [1] + Running / [2] - Running     bssh: same since 9c1cb93
#
# bash --posix lists its own format and reaps differently, so this is not a
# cases/ entry.
sleep 0.2 & sleep 0.2 &
wait %2
jobs
sleep 0.1 & sleep 0.3 &
wait %1
sleep 0.1 &
jobs
