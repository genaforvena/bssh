#!/bin/sh
# fg and bg with no job control: dash resolves the %spec first and then
# says the job was not created under job control; a spec which names no
# job is a "No such job" error, and a bare number or pid never matches.
# Measured with dash 0.5.12.
fg 2>&1; echo "fg=$?"
bg 2>&1; echo "bg=$?"
fg %1 2>&1; echo "fg1=$?"
fg %- 2>&1; echo "fgprev=$?"
bg %- 2>&1; echo "bgprev=$?"
fg nosuch 2>&1; echo "fgnamed=$?"
fg 12345 2>&1; echo "fgpid=$?"
sleep 0.1 &
fg %1 2>&1; echo "fgjob=$?"
bg %1 2>&1; echo "bgjob=$?"
fg 2>&1; echo "fgcur=$?"
fg %+ 2>&1; echo "fgplus=$?"
wait
fg %1 2>&1; echo "fgdone=$?"
