#!/bin/sh
# jobs after wait, measured 2026-12-13 at HEAD b96a7a8 (dash 0.5.12):
#
#   sleep 0.2 & sleep 0.2 &
#   wait %2
#   jobs
#   dash: [2] + Done / [1] + Done     bssh: [1] + Done only
#
# A single waited job vanishes entirely from bssh's listing, and bssh's
# numbering also skips a hole a waited job left:
#
#   sleep 0.1 & sleep 0.3 &
#   wait %1
#   sleep 0.1 &
#   jobs
#   dash: [1] + Running / [2] - Running     bssh: [3] + Running / [2] - Running
#
# dash keeps a waited job listed once as Done and reuses its number for the
# next job (lowest free); bssh hides it in the numbering pass too and takes
# max+1. Cause: jobsTable hides waited jobs where newBgProc numbers, and
# jobsBuiltin hides each job as it lists it. bash --posix lists its own
# format and reaps differently, so this is not a cases/ entry.
sleep 0.2 & sleep 0.2 &
wait %2
jobs
sleep 0.1 & sleep 0.3 &
wait %1
sleep 0.1 &
jobs
