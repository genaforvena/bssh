#!/bin/sh
# CHLD trap ordering: after a foreground command ends, sh runs the CHLD trap
# before the next statement, so sh prints c|a|c|b. bssh used to print a|b,
# because pollChld only looked at background jobs; bssh now records each
# finished foreground child too (TestChldTrapForeground). Also covered with
# `trap : CHLD; echo a | cat`, and background jobs match sh as well.
trap 'echo c' CHLD
sleep 0.1
echo a
sleep 0.1
echo b
