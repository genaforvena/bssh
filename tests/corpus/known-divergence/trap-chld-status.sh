#!/bin/sh
# CHLD trap $? divergence: sh (dash) shows the status of the child whose
# death fired the trap (3; the wait that reaps it also returns 3, twice).
# bssh shows 0 in the handler but the right 3 from wait; bash --posix is
# wrong twice over (145 = 128+17, SIGCHLD) in both places. bssh matches
# neither; the corpus compares against sh, so this stays a divergence.
trap 'echo chld-$?' CHLD
(exit 3) &
wait %1
echo after-wait-$?
kill -CHLD $$
echo done-$?
