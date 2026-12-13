#!/bin/sh
# jobs after wait, measured 2026-12-13 at HEAD 2a17fcc (dash 0.5.12):
#
#   sleep 0.2 & sleep 0.2 &
#   wait %2
#   jobs
#   dash: [2] + Done / [1] + Done     bssh: [1] + Done only
#
# A single waited job vanishes entirely from bssh's listing (dash keeps it
# listed once as Done). A waited job's number is also not reused: bssh takes
# max+1 where dash takes the lowest free number:
#
#   sleep 0.1 & sleep 0.3 &
#   wait %1
#   sleep 0.1 &
#   jobs
#   dash: [1] + Running / [2] - Running     bssh: [3] + Running / [2] - Running
#
# Two more probes, same rule:
#
#   sleep 0.1 & wait %1; jobs
#   dash: [1] + Done     bssh: nothing
#
#   sleep 0.1 & sleep 0.1 &
#   wait %1
#   sleep 0.5 & jobs
#   dash: [1] + Running / [2] - Done
#   bssh: [3] + Running / [2] - Done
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
