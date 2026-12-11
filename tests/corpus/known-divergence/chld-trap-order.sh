#!/bin/sh
# CHLD trap ordering: after a foreground command ends, sh runs the CHLD trap
# before the next statement, so dash prints c|a|c|b. bssh prints a|b: the
# trap never runs for a foreground command. The same script under upstream
# mvdan interp with its default handler also prints a|b, so this is not a
# bssh exec-handler issue: pollChld only looks at background jobs, and a
# foreground child is never one (dash has no background job either and still
# fires CHLD: Linux marks a forked child with SIGCHLD even without SA_NOCLDWAIT,
# see strace: wait4 returns the child, then SIGCHLD, then ECHILD).
# Also reproduced with `trap : CHLD; echo a | cat`. Background jobs do run
# the trap, matching dash (j1-j3 probes: `(exit 3) & wait %1`).
trap 'echo c' CHLD
sleep 0.1
echo a
sleep 0.1
echo b
