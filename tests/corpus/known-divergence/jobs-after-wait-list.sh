#!/bin/sh
# jobs after wait, measured 2026-12-13 at HEAD 01c3743 (dash 0.5.12):
#
#   sleep 0.2 & sleep 0.2 &
#   wait %2
#   jobs
#   dash: [2] + Done / [1] + Done     bssh: same, but [1] + Running in 4 of 40
#
# That first block is not bssh's alone: dash itself printed [1] + Running in
# 1 of 20 runs, so it is a race in both. A waited job stays listed once as
# Done (ce643d4) and a new job takes the lowest free number (9c1cb93), both
# as in dash.
#
# The remaining race, measured at 01c3743 (40 runs each way): `wait %2`
# returns before job 1's exit is recorded, because a job's done channel
# closes only after exitSubshell and releaseHolds (runner.go:528-533).
#   (exit 3) & (exit 4) & wait %2; jobs
#   dash: [2] + Done(4) / [1] + Done(3)   bssh: [1] + Running in 29 of 40
# `wait %2; wait %1` is deterministic, which is why the committed test
# passes; the race itself stays open. Breaker's DM #630.
#
# Re-measured 2026-12-21 at HEAD 2a8d095 (dash 0.5.12, one-machine network):
# still open, and worse than it looked: bssh [1] + Running in 36 of 40, dash
# 0 of 40. `wait %2; wait %1` is now 0 of 40 (a second wait takes the job
# out), and `p=$!; ...; wait $p; jobs` still races: [2] + Running in 3 of 40.
# Sent to builder again this wake.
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
