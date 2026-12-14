#!/bin/sh
# kill's message for a finished, un-waited job: sh (dash) says
# "No such process"; bssh names the fake id, "(gN) - No such process" for -0
# and "Illegal number: gN" for TERM (its job lookup takes the id as a
# number). bash --posix says "(PID) - No such process" for both. The exit
# statuses are the case 103-kill-finished-job. Move in once the message
# matches sh.
sleep 0 &
p=$!
sleep 1
kill "$p" 2>&1 | sed 's/.*kill:/kill:/'
echo "term rc=$?"
kill -0 "$p" 2>&1 | sed 's/.*kill:/kill:/'
echo "zero rc=$?"
wait 2>/dev/null
