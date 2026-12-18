#!/bin/sh
# An arithmetic parse error in a body that never runs, and a line that runs
# part of itself before one. dash reads and runs one command unit at a time,
# and expands a word only when it runs it: a body that does not run is never
# expanded. bssh runs the statements of a line as it parses them, but an
# arithmetic error inside a body that never runs is reported while bssh
# parses that body, so it stops there and runs nothing after it on the line.
# Same family as arith-parse-error-subshell.sh: dash's unit is the and-or
# list, bssh's is the script.
#
#   dash 0.5.12: one, then the error for line 1; the never-run bodies
#                below are silent, rc=0
#   bssh:        one and the same error line, rc=2; then the
#                if line's error, rc=2, no after-if
#
#   bash --posix: one, then its own error wording, rc=1

# Re-measured 2026-12-18 at HEAD (breaker, dash 0.5.12): the `echo one` line
# now agrees and the never-run bodies still do not. (First measured
# 2026-12-16: once the bodies below move ahead of the failing line, dash runs
# them all and exits 0 while bssh still stops at the first one.)
echo one; echo $((1 +)); echo after-line
if false; then echo $((1 +)); fi
echo after-if
while false; do echo $((1+)); done
echo after-while
case x in y) echo $((1+)) ;; esac
echo after-case
for i in; do echo $((1+)); done
echo after-for
f() { echo $((1+)); }
echo after-fn
