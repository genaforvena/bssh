#!/bin/sh
# POSIX (XCU 2.8.1): `set -e` is ignored in a compound command whose status is
# tested by && or ||, and in any command of a pipeline but the last. sh prints
# "unreachable" here; mvdan's interpreter used to stop at `false` and print
# "tested: 1", because the subshell did not inherit that exception.
( set -e; echo one; false; echo unreachable ) || echo "tested: $?"
( set -e; echo two; false; echo unreachable ) && echo yes
if ( set -e; false; echo after-if ); then echo taken; fi
( set -e; false; echo unreachable ) | cat; echo "pipeline: $?"
{ set -e; false; echo brace-done; } || echo recovered
