#!/bin/sh
# jobs: which arguments name a job, and the + / - marks with specs.
#
# Measured 2026-12-14 at HEAD 8deb634 (dash 0.5.12), bssh built from that
# commit on the one-machine alpha.net network. dash reads a jobs argument
# as a %jobspec only; bssh also accepts a bare job number, a bare command
# word and a pid ($!):
#
#   sleep 5 & jobs 1        dash: jobs: No such job: 1        (2)
#                           bssh: jobs: 1: no such job       (1)
#   sleep 5 & jobs extra    dash: jobs: No such job: extra    (2)
#                           bssh: jobs: extra: no such job   (1)
#   sleep 5 & jobs $!       dash: jobs: No such job: PID      (2)
#                           bssh: [1] + Running              (0)
#
# With two jobs and a spec, dash lists in spec order and keeps the + / -
# marks of the job table (the newest job is + whatever is listed):
#
#   sleep 5 & sleep 5 & jobs %2 %1
#     dash: [2] + Running / [1] - Running
#     bssh: [1] + Running / [2] - Running
#
# (bssh lists the specs in table order, not in the order given, and puts +
# on the first listed line instead of on the newest job.)
#
# A background subshell has no process of its own in bssh, so $!, jobs -p
# and jobs -l show the job id g1 where dash shows a pid:
#
#   (sleep 5) & jobs -p %1   dash: PID                 bssh: g1
#   (sleep 5) & jobs -l %1   dash: [1] + PID Running   bssh: [1] + g1 Running
#
# The bare-number, command-word and pid forms are bash/ash behaviour, not
# sh's; -p/-l differ only for a job that is not one external program (a
# plain `sleep 5 &` has its real pid in both).
sleep 5 & p=$!
jobs 1
echo "n1=$?"
kill $p
wait $p 2>/dev/null || :
sleep 5 & p=$!
jobs extra
echo "word=$?"
kill $p
wait $p 2>/dev/null || :
sleep 5 & p=$!
jobs $p
echo "pid=$?"
kill $p
wait $p 2>/dev/null || :
sleep 5 & a=$!
sleep 5 & b=$!
jobs %2 %1
echo "order=$?"
kill $a $b
wait || :
(sleep 5) & p=$!
jobs -p %1
echo "subp=$?"
kill $p
wait $p 2>/dev/null || :
(sleep 5) & p=$!
jobs -l %1
echo "subl=$?"
kill $p
wait $p 2>/dev/null || :
