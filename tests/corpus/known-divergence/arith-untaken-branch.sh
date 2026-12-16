#!/bin/sh
# An arithmetic parse error in a body that never runs, and a line that runs
# part of itself before one. dash reads and runs one command unit at a time,
# and expands a word only when it runs it: the complete statements before the
# error on a line have already run, and a body that does not run is never
# expanded. bssh parses the whole script first and reports the arithmetic
# error while parsing, so it stops at the first one and runs nothing of that
# line. Same family as arith-parse-error-subshell.sh: dash's unit is the
# and-or list, bssh's is the script.
#
#   dash 0.5.12: one, then the error for line 1, rc=2
#   bssh:        no `one`, the same error line, rc=2
#   bash --posix: one, then its own error wording, rc=1
#
# Measured 2026-12-16 at HEAD with dash 0.5.12 on a one-machine network
# (alpha.net). Once the bodies below move ahead of the failing line, dash
# runs them all and exits 0 while bssh still stops at the first one.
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
