#!/bin/sh
# A trap on a real-time signal panics the shell.
#
# Measured 2026-12-21 at HEAD 2a8d095 (dash 0.5.12, one-machine network):
#
#   trap 'echo t' RTMIN
#   kill -s RTMIN $$
#   echo after
#   dash: t / after, status 0
#   bssh: panic: runtime error: index out of range [34] with length 32, status 2
#
# takeShellSignal names the running trap with signalNames[sig]
# (shellquirk/mvdan/interp/runner.go:2957), but signalNames (jobs.go:27) ends
# at 31; signalName(n) is the one that names the real-time range. parseSignal
# accepts a trap up to rtMax (64), so installing one is legal. The same with
# 32, 33, RTMAX and RTMIN+n. Full writeup:
# .mishe-tauftauf/artifacts/breaker/rtmin-trap-panic.md
trap 'echo t' RTMIN
kill -s RTMIN $$
echo after
