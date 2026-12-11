#!/bin/sh
# `kill %job` exit status: sh (dash) exits 2 on a job spec that names no
# process or no job; bssh exits 1. The message differs too (dash says
# "No such process" / "No such job", bssh "no such job"), but only the
# status is compared here. bash --posix agrees with bssh. The design
# (rule 5) says bssh follows sh, so this stays a divergence until the
# reference is chosen. The live-job half (dash does not kill %1, bash and
# bssh do) is in kill-jobspec-setu.sh, which also covers set -u.
kill %1 2>/dev/null
echo "nosuch=$?"
kill %99 2>/dev/null
echo "badjob=$?"
