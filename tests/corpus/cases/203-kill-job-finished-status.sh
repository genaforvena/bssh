#!/bin/sh
# kill %1 on a finished, un-waited job: sh (dash) says "No such process" and
# fails (1), and bssh does too. bash --posix still succeeds (0), hence
# .no-sanity. Moved from known-divergence 2026-12-16: measured at HEAD on a
# one-machine network, bssh prints `job rc=1` as dash 0.5.12 does.
# The job's message wording is still a divergence
# (known-divergence/kill-finished-job-message.sh).
sleep 0 &
sleep 1
kill %1 2>/dev/null; echo "job rc=$?"
wait 2>/dev/null
