#!/bin/sh
# getopts: OPTIND is dash's index of the next word to read, so a joined
# group (-ab) counts its word as read after the first letter, an invalid
# letter inside a word keeps the rest of that word running, and assigning
# OPTIND restarts the scan at that word.
#
# Originally recorded as a divergence; the getopts OPTIND scan rework
# (f977e62) made bssh agree with dash line for line. Re-measured 2026-12-16 at
# HEAD 657c659 on a one-machine network: identical to dash 0.5.12, exit 0.
# bash --posix differs (it keeps OPTIND at the group's first word and does
# not restart on an in-group OPTIND assignment), hence .no-sanity.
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
