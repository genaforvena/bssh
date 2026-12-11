#!/bin/sh
# FIXED at 8597273 (trap and kill share the full signal table): dash,
# busybox ash and bssh all run each trap and carry on, so this now matches
# and can move into cases/. Kept because the corpus may still pick a
# reference that differs. Originally: trap only accepted the eight signals in
# signalNames (HUP INT QUIT ABRT KILL ALRM TERM CHLD); sh traps USR1, USR2,
# PIPE, WINCH and the rest. Found by breaker 2026-12-11 at a8c4906: dash and
# bash --posix ran each trap and carried on; bssh printed "trap: USR1:
# invalid signal specification" and, since the fatal-error change (2a83faa),
# exited the script with 2.
trap 'echo got-usr1' USR1
kill -USR1 $$
echo after-usr1
trap 'echo got-pipe' PIPE
kill -PIPE $$
echo after-pipe
trap 'echo got-winch' WINCH
kill -WINCH $$
echo after-winch
