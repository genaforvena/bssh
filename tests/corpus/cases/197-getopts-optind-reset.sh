#!/bin/sh
# getopts: a reassigned OPTIND restarts the scan, and a few word edges.
#
# dash treats OPTIND as the index of the next word, clamps a value past the end
# back to 1, and resets its in-word position when OPTIND is written.
#
# Promoted from known-divergence 2026-12-15 after the getopts rework: bssh now
# matches dash 0.5.12 (host) and 0.5.13.5 (alpine container) on every line.
# bash --posix differs on B1, C1, E1, F1, G1 and H1 (it does not clamp OPTIND
# past the end, keeps `-` as a word, and treats a missing argument and operands
# after the name differently), hence .no-sanity.
# F1's wording (`No arg for -b option`) is dash's and is also covered by
# getopts-diagnostics.sh; only F1's status and OPTIND differ here.
# Run this under bssh and dash and compare:
#
#   sh 197-getopts-optind-reset.sh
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
