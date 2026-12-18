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
#   dash 0.5.12: after-if after-while after-case after-for after-fn,
#                then one and the error for the last line, rc=2
#   bssh:        the if line's error at once, rc=2, no after-if and nothing
#                after it
#
#   bash --posix: its own error wording, rc=1
#
# The never-run bodies come first on purpose: with the failing line first,
# both shells stop there and the bodies below it prove nothing. Measured
# 2026-12-18 at HEAD (breaker, dash 0.5.12, one-machine alpha.net): the
# bodies alone diverge as above; the `echo one` line now prints `one` in
# both before the error, so it moved to the end where both shells reach it.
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
echo one; echo $((1 +)); echo after-line
