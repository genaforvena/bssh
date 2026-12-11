#!/bin/sh
# `kill %job` on a job that is not there: sh (dash) says "No such job" with
# status 2; bssh now does too (TestKillNoSuchJob). bash --posix still says 1,
# so this stays a divergence from the corpus's bash reference, not from sh.
# The live-job half (dash does not kill %1, bash and bssh do) is in
# kill-jobspec-setu.sh, which also covers set -u.
kill %1 2>/dev/null
echo "nosuch=$?"
kill %99 2>/dev/null
echo "badjob=$?"
