#!/bin/sh
# An arithmetic parse error in a later statement of a compound command keeps
# the earlier statements of that command from running in bssh; dash runs
# them first. Found by breaker 2026-12-18 at HEAD ffa0d5f (dash 0.5.12,
# one-machine network), and the same output comes from 5e75d8b, before
# builder's b68086e, so it is not that change's.
#
#   { echo hi; echo $(( 1+ )); }   dash: `hi`, then the error, st=2
#                                 bssh: the error only, st=2
#
# The same for ( ), if, for, and while bodies, and for every arithmetic parse
# error tried except `@`:
#   ( echo hi; echo $(( 1+ )) )
#   if true; then echo hi; echo $(( 1+ )); fi
#   for x in 1; do echo hi; echo $(( 1+ )); done
#   { echo hi; echo $(( 1 2 )); }        { echo hi; echo $(( 1 ? 2 )); }
#   { echo hi; echo $(( 1 = 2 )); }      { echo hi; echo $(( i = 1 2 )); }
# `{ echo hi; echo $(( @ )); }` prints hi in both. A top-level `;` list
# (`echo hi; echo $(( 1+ ))`) also prints hi in both: bssh runs a line's
# statements as it parses them, but a compound command is parsed whole
# before any of it runs.
#
# This is also the cause of the scope split in arith-readonly-before-parse-
# error.sh: there the readonly is in an earlier statement of the same
# compound, so bssh has not set it when it words the parse error:
#   ( readonly i=5; echo $(( i = 1 2 )) )
#     dash: i: is read only      bssh: arithmetic expression: expecting EOF
# while `readonly i=5; ( echo $(( i = 1 2 )) )` matches, the readonly having
# run on an earlier line. Likewise `{ x=abc; echo $(( x[1] )); }` is dash's
# `Illegal number: abc` and bssh's `expecting EOF`.
#
#   dash arith-parse-error-preempts-earlier-commands.sh
#   bssh net arith-parse-error-preempts-earlier-commands.sh
{ echo hi; echo $(( 1+ )); }
