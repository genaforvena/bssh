#!/bin/sh
# getopts: `set --` restarts the scan at the first word.
#
# Re-measured 2026-12-15 at HEAD df22fe8, in an alpine container (dash
# 0.5.13.5) and on the host (dash 0.5.12); both dashes agree on every line.
# bssh keeps its scan index across `set --`, so the second scan starts where
# the first stopped, and an in-word position survives into the new words:
#
#   K1  first scan          dash: o=a OPTIND=2  bssh: o=a OPTIND=2
#   K2  set -- -b y         dash: o=b OPTIND=2  bssh: o=? OPTIND=2
#   K5  set -- -e -f       dash: o=e OPTIND=2  bssh: o=f OPTIND=3
#
# K2: bssh is past the only word, so it finds nothing; K5: bssh is still
# inside the old `-e` word and reads its `f`.
#
# Run this under bssh and dash and compare:
#
#   sh getopts-set-resets.sh
set -- -a x
getopts a o; echo "K1 o=$o OPTIND=$OPTIND"
set -- -b y
getopts b o; echo "K2 o=$o OPTIND=$OPTIND"
set -- -e -f
getopts ef o; echo "K5 o=$o OPTIND=$OPTIND"
