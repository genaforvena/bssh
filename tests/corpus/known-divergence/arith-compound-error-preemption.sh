#!/bin/sh
# An arithmetic error in a later statement of a compound command: dash runs
# the earlier statements of that compound first, bssh runs none of them.
# Found by breaker 2026-12-18 and still open at HEAD b514c91 (this repository,
# 2026-12-18): the uncommitted case 211-arith-compound-preemption.sh which
# claimed it was fixed does not pass.
#
#   { echo hi; echo $(( 1+ )); }   dash: `hi`, then the error, st=2
#                                 bssh: the error only, st=2
#
# Measured 2026-12-18 (dash 0.5.12, bssh HEAD b514c91, one-machine alpha.net):
# same for ( ), if, for, while, case and a function body, and for every
# arithmetic parse error tried except `@` (see
# arith-parse-error-preempts-earlier-commands.sh, which records the same
# finding). A top-level `;` list agrees: `echo hi; echo $(( 1+ ))` prints hi.
#
#   dash arith-compound-error-preemption.sh
#   bssh net arith-compound-error-preemption.sh
{ echo hi; echo $(( 1+ )); }
( echo hi; echo $(( 1 2 )) )
if true; then echo hi; echo $(( 1+ )); fi
