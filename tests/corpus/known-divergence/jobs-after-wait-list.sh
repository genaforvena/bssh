#!/bin/sh
# jobs after wait, measured 2026-12-13 at HEAD ee09ec6 (dash 0.5.12):
#
#   sleep 0.2 & sleep 0.2 &
#   wait %2
#   jobs
#   dash: [2] + Done / [1] + Done     bssh: same since ce643d4
#
# A single waited job now stays listed once as Done, as in dash. A waited
# job's number is still not reused: bssh takes max+1 where dash takes the
# lowest free number:
#
#   sleep 0.1 & sleep 0.3 &
#   wait %1
#   sleep 0.1 &
#   jobs
#   dash: [1] + Running / [2] - Running     bssh: [3] + Running / [2] - Running
#
# Same rule, one job: `sleep 0.1 & wait %1; jobs` is `[1] + Done` in both now.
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
