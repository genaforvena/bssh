#!/bin/sh
# getopts: OPTIND is dash's index of the next word to read, so a joined
# group (-ab) counts its word as read after the first letter, an invalid
# letter inside a word keeps the rest of that word running, and assigning
# OPTIND restarts the scan at that word.
#
# Re-measured 2026-12-15 at HEAD 3387b5a: dash 0.5.12 (host) and 0.5.13.5
# (alpine container) agree on every line. bssh differs:
#
#   1  first letter of -ab   dash: o=a OPTIND=2   bssh: o=a OPTIND=1
#   5  invalid -x in -xa     dash: o=? OPTIND=2   bssh: o=? OPTIND=3
#   6  the a after -x        dash: o=a OPTIND=2   bssh: o=? OPTIND=3
#   7  -a then -b            dash: o=a OPTIND=2   bssh: o=? OPTIND=3
#   8  second of -a -b       dash: o=b OPTIND=3   bssh: o=? OPTIND=3
#   9  first of -abc         dash: o=a OPTIND=2   bssh: o=? OPTIND=3
#   10 OPTIND=3 in -abc      dash: o=a OPTIND=2   bssh: o=? OPTIND=3
#
# Lines 2-4 and 11 agree. bssh keeps its own scan index instead of OPTIND:
# it does not advance OPTIND on the first letter of a joined group (1), and
# once it hits an invalid letter it stops reading the rest of that word and
# every later word (5-10). bash --posix differs from dash too (it keeps
# OPTIND at the group's first word and does not restart on an in-group
# OPTIND assignment), hence .no-sanity.
#
# Run this under bssh and dash and compare:
#
#   sh getopts-joined-group.sh
OPTIND=1
set -- -ab -c
getopts ab o; echo "1 o=$o OPTIND=$OPTIND"
getopts ab o; echo "2 o=$o OPTIND=$OPTIND"
getopts ab o; echo "3 o=$o OPTIND=$OPTIND"
getopts ab o; echo "4 st=$? o=$o OPTIND=$OPTIND"
set -- -xa
getopts a o; echo "5 o=$o OPTIND=$OPTIND"
getopts a o; echo "6 o=$o OPTIND=$OPTIND"
set -- -a -b
getopts ab o; echo "7 o=$o OPTIND=$OPTIND"
getopts ab o; echo "8 o=$o OPTIND=$OPTIND"
set -- -abc
getopts abc o; echo "9 o=$o OPTIND=$OPTIND"
OPTIND=3
getopts abc o; echo "10 o=$o OPTIND=$OPTIND"
OPTIND=2
getopts abc o; echo "11 o=$o OPTIND=$OPTIND"
