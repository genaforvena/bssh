#!/bin/sh
# trap only accepts the eight signals in signalNames (HUP INT QUIT ABRT KILL
# ALRM TERM CHLD); sh traps USR1, USR2, PIPE, WINCH and the rest. Found by
# breaker 2026-12-11 at a8c4906: dash and bash --posix run each trap and
# carry on; bssh prints "trap: USR1: invalid signal specification" and, since
# the fatal-error change (2a83faa), exits the script with 2.
trap 'echo got-usr1' USR1
kill -USR1 $$
echo after-usr1
trap 'echo got-pipe' PIPE
kill -PIPE $$
echo after-pipe
trap 'echo got-winch' WINCH
kill -WINCH $$
echo after-winch
