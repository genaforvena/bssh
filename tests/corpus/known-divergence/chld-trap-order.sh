#!/bin/sh
# CHLD trap ordering: after a foreground command ends, sh runs the CHLD trap
# before the next statement, so dash prints c|a|c|b. bssh usually prints
# a|c|b|c (sometimes a|c|b): the trap for the first sleep runs after `echo a`,
# and the last one after `echo b`. Deterministic in shape, not in exact count;
# each run takes ~0.4s.
trap 'echo c' CHLD
sleep 0.1
echo a
sleep 0.1
echo b
