#!/bin/sh
# The "Illegal number" error of the owner's usage log (stumble 310e177f),
# in a subshell so the script reaches the rest: a bad arithmetic value.
# dash exits the subshell with 2, and so does bssh; the wording goes to
# stderr, which the corpus shows only on failure.
#
#   x=1+; echo $((x))      dash: Illegal number: 1+
#
# A non-number in a special variable (`export OPTIND=x`) is not here: dash
# 0.5.12 (host) rejects it as a fatal `Illegal number` while 0.5.13.5
# (alpine, the row 2.1 reference) accepts it. The two dashes also word a
# division by zero differently ("division error" against "division by
# zero"), so that line is left out too. Sanity run skipped: bash --posix
# exits 1 with its own wording where dash exits 2.
( x=1+; echo $((x)) )
echo "st=$?"
