#!/bin/sh
# The "Illegal number" errors of the owner's usage log, one per subshell so
# all run: a bad arithmetic value, and a special variable assigned a
# non-number through export/readonly (OPTIND). dash exits each subshell with
# 2 and so does bssh; the wording goes to stderr, which the corpus shows only
# on failure. Sanity run skipped: bash accepts both (OPTIND is an ordinary
# variable there), so only the --bssh comparison against dash means anything.
#
#   x=1+; echo $((x))      dash: Illegal number: 1+
#   export OPTIND=x       dash: export: Illegal number: x
#   readonly OPTIND=x     dash: readonly: Illegal number: x
#   echo $((1/0))         dash: arithmetic expression: division by zero
( x=1+; echo $((x)) )
echo "st=$?"
( export OPTIND=x )
echo "st=$?"
( readonly OPTIND=x )
echo "st=$?"
( echo $((1/0)) )
echo "st=$?"
