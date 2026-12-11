#!/bin/sh
# $! of a background job
#
# bssh expands $! to a job id such as g1, not a process id, while dash, ash
# and bash give the pid. `kill $!` still works in bssh because kill looks the
# job id up in its job table (shellquirk/mvdan/interp/api.go, bgProcID), but
# every other use of $! -- `wait $!`, `echo $! > pidfile`, a program taking it
# as an argument -- sees a word that is not a pid.
#
# bssh: g1            sh: 12345
#
# The id is stable within a run (g1 for the first job), so this script prints
# only whether $! is a number, which is deterministic.
sleep 0.1 &
case $! in
*[!0-9]*) echo "not a number: $!" ;;
*) echo "a pid" ;;
esac
wait
