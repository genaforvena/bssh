#!/bin/sh
# `wait` on a job the shell killed: sh (dash) and busybox ash print the job
# message `Terminated` on stderr before wait returns 143; bssh prints
# nothing (status 143 is the same). bash --posix prints nothing either, so
# the corpus's bash reference is on bssh's side here; the aim is sh.
#
#   sh wait-terminated-message.sh 2>&1
#   bssh net wait-terminated-message.sh 2>&1
#
# Measured 2026-12-12 on 4e53cc9. The pid of the job is not printed.
sleep 5 &
p=$!
kill $p
wait $p
echo "st=$?"
