#!/bin/sh
# The `jobs` listing format. sh (dash 0.5.12) prints, for a running job,
#   [1] + Running<18 spaces>
# -- a space after `]`, the `+` marker on its own, the state padded to 25
# columns, and no command text at all. busybox ash 1.36 prints the same shape
# as `[1]+ Running`; bash --posix prints bssh's shape with the command. bssh
# prints
#   [1]+  Running                    sleep 0.2 &
# -- no space after `]`, two spaces after the marker, the command appended --
# and keeps a finished job in the table until it is printed, so after a second
# job starts it also lists the first: `[2]+ Exit 3 (exit 3)` where dash says
# `[1] + Done(3)` and no longer has job 1.
#
#   sh jobs-listing.sh
#   bssh net jobs-listing.sh
#
# Measured 2026-12-12 on 4e53cc9 with dash 0.5.12, busybox ash 1.36 and
# bash --posix. The listing goes through a file: `jobs` in a subshell (a
# pipeline) is empty in dash and bssh. Output is normalised with
# `sed 's/  */ /g'`; `jobs -l` (pid) is left out as it is not deterministic.
sleep 0.2 &
jobs > jobs.out
sed 's/  */ /g' jobs.out
wait
(exit 3) &
sleep 0.2
jobs > jobs.out
sed 's/  */ /g' jobs.out
wait
rm -f jobs.out
