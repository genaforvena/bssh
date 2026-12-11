#!/bin/sh
# `wait %job` on a job that is not there: sh (dash) says "No such job" and the
# status is a usage error, 2; bssh now does too (TestWaitNoSuchJob). A bare pid
# that is no child is 127 in both. bash --posix still says 127 for the %job, so
# this stays a divergence from the corpus's bash reference, not from sh.
wait %99 2>/dev/null
echo "job=$?"
wait 999999 2>/dev/null
echo "pid=$?"
