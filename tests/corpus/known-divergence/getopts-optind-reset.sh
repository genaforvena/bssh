#!/bin/sh
# getopts: a reassigned OPTIND restarts the scan, and a few word edges.
#
# dash treats OPTIND as the index of the next word, clamps a value past the end
# back to 1, and resets its in-word position when OPTIND is written. bssh keeps
# its own argidx and scan state, so it differs on most of these edges.
#
# Re-measured 2026-12-15 at HEAD df22fe8 in an alpine container (dash 0.5.13.5,
# the row 2.1 reference; the host's 0.5.12 agrees on every line of this script):
#
#   B1  OPTIND=99 with one word   dash: o=a OPTIND=2   bssh: o=? OPTIND=99
#   C1  OPTIND=0                 dash: o=a OPTIND=2   bssh: o=a OPTIND=0
#   D2  word after `--`          dash: o=a OPTIND=3   bssh: o=a OPTIND=3
#   E1  lone `-`                 dash: OPTIND=1       bssh: OPTIND=3
#   F1  missing argument         dash: st=0 OPTIND=2  bssh: st=1 OPTIND=3
#   G1  -bval                    dash: o=b arg=val    bssh: o=? OPTIND=3
#   H1  operands after name      dash: o=a OPTIND=2   bssh: o=? OPTIND=3
#   I1  no words                 dash: OPTIND=1       bssh: OPTIND=3
#
# B1, C1, E1, F1, G1, H1 and I1 still differ; D2 was fixed by the 2026-12-15
# getopts rework. F1's wording (`No arg for -b option`) is dash's and is also
# covered by getopts-diagnostics.sh; only F1's status and OPTIND differ here.
# Run this under bssh and dash and compare:
#
#   sh getopts-optind-reset.sh
set -- -ab
OPTIND=99
getopts ab o; echo "B1 o=$o OPTIND=$OPTIND"
set -- -ab
OPTIND=0
getopts ab o; echo "C1 o=$o OPTIND=$OPTIND"
set -- -- -a
getopts a o; echo "D1 st=$? o=$o OPTIND=$OPTIND"
getopts a o; echo "D2 st=$? o=$o OPTIND=$OPTIND"
set -- - -a
getopts a o; echo "E1 st=$? o=$o OPTIND=$OPTIND"
set -- -b
getopts b: o 2>/dev/null; echo "F1 st=$? o=$o OPTIND=$OPTIND"
set -- -bval
getopts b: o; echo "G1 o=$o arg=${OPTARG-unset} OPTIND=$OPTIND"
set -- -a
getopts a o -a extra; echo "H1 st=$? o=$o OPTIND=$OPTIND"
set --
getopts a o; echo "I1 st=$? OPTIND=$OPTIND"
