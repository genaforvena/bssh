#!/bin/sh
# jobs after wait, measured 2026-12-13 at HEAD 01c3743 (dash 0.5.12):
#
#   sleep 0.2 & sleep 0.2 &
#   wait %2
#   jobs
#   dash: [2] + Done / [1] + Done     bssh: same, but [1] + Running in 4 of 40
#
# The race below is what remains: `wait %2` can return before job 1's exit
# is recorded, so jobs (and a second `wait %1`-less run) may still see job 1
# Running. A waited job stays listed once as Done (ce643d4) and a new job
# takes the lowest free number (9c1cb93), both as in dash.
#
# The remaining race, measured at 01c3743 (40 runs each way): `wait %2`
# returns before job 1's exit is recorded, because a job's done channel
# closes only after exitSubshell and releaseHolds (runner.go:528-533).
#   (exit 3) & (exit 4) & wait %2; jobs
#   dash: [2] + Done(4) / [1] + Done(3)   bssh: [1] + Running in 29 of 40
# `wait %2; wait %1` is deterministic, which is why the committed test
# passes; the race itself stays open. Breaker's DM #630.
#
#   sleep 0.1 & sleep 0.3 &
#   wait %1
#   sleep 0.1 &
#   jobs
#   dash: [1] + Running / [2] - Running     bssh: same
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
