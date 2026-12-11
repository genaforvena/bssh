#!/bin/sh
# kill %job and set -u exit-status splits: bssh follows bash, sh (dash)
# differs. Verified 2026-12-10, 3 runs each, stable:
#  - kill %1 on a live background job: dash exits 1 ("No such process")
#    and does not kill it (wait takes the full sleep); bash and bssh
#    kill it at once, $? = 0.
#  - kill %99 (no such job): dash $? = 2 ("No such job"); bash $? = 1.
#    bssh now gives 2 like dash (commit in TestKillNoSuchJob), so only
#    the live-job half and the next point still diverge.
#  - set -u on an unset expansion: dash exits the script with 2
#    ("parameter not set"); bash and bssh exit with 1
#    ("unbound variable" — bssh wording matches bash exactly).
# The corpus compares against sh, so these cannot be cases/ until the
# reference is chosen: dash parity, or bash parity (current bssh).
# The set -u half aborts the script, so it comes last.
sleep 5 &
kill %1
echo "killpct=$?"
wait
echo "waited=$?"
kill %99
echo "nosuch=$?"
set -u
echo "${UNSET_VAR_XYZ}"
echo after
