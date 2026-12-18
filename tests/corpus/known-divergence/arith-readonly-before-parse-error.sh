#!/bin/sh
# A read-only assignment target before a later parse error: dash reports the
# read-only error while bssh reports the parse error. Both exit 2, nothing on
# stdout. Measured 2026-12-18 at HEAD 4be7359 (dash 0.5.12, one-machine
# network); the file and line prefix is left off.
#
#   readonly i=5; echo $(( i = 1 2 ))    dash: i: is read only
#                                        bssh: arithmetic expression: expecting EOF: " i = 1 2 "
#   readonly i=5; echo $(( i += x[1] ))  dash: i: is read only
#                                        bssh: arithmetic expression: expecting EOF: " i += x[1] "
#
# Not every later parse error is shadowed: `i = (1 2)`, `i = @`, `i = 1 ? 2`
# and `i += 1 +` are the parse error in both, and a runtime error in the
# value (`i = 1/0`) is reported by both. Without the readonly i (`i=5`)
# `i = x[1]` is the parse error in both.
#
# Re-measured 2026-12-18 at HEAD b3ea62e (breaker, after builder's b68086e):
# at top level both now say `i: is read only`, so the two lines below are the
# remaining split: a readonly set in the same subshell or function that
# reads it still loses to the parse error in bssh, while
# `readonly i=5; ( echo $(( i = 1 2 )) )` (set in the parent) matches. Same
# for `f() { readonly i=5; echo $(( i = 1 2 )); }; f`, `i = x[1]`, `i = abc 2`
# and `i += 1 2`. And in a subshell a runtime error in the value loses too:
# `( readonly i=5; x=abc; echo $(( i = x[1] )) )` is dash's `Illegal number:
# abc` and bssh's `expecting EOF`, though `i = 1/0` agrees. The cause is not
# readonly: bssh parses a whole compound command before running any of it,
# while dash runs it statement by statement, so the readonly has not run when
# bssh words the error (`{ echo hi; echo $(( 1+ )); }` loses `hi` in bssh and
# not in dash). See arith-parse-error-preempts-earlier-commands.sh.
#
# bssh ends at the first parse error, so the second line's bssh output was
# measured on its own (( readonly i=5; echo $(( i += x[1] )) )).
#
#   dash arith-readonly-before-parse-error.sh
#   bssh net arith-readonly-before-parse-error.sh
( readonly i=5; echo $(( i = 1 2 )) )
( readonly i=5; echo $(( i += x[1] )) )
