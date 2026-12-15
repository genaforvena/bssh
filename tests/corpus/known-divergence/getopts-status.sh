#!/bin/sh
# getopts: OPTIND inside a joined option group, and an unknown option.
#
# dash walks a joined group `-ab` one letter per call and leaves OPTIND at
# 2 until the group is used up (a:2 b:2); bssh reports OPTIND=1 for the first
# letter of the group. An unknown option prints `Illegal option -z` (dash's
# wording, fixed 2026-12-15 in cases/190-getopts-diagnostics.sh) and returns 0
# with o=?, as dash; bssh still returns 1 for it.
#
# bssh: joined=a:1 b:2 bad=1
# sh:   joined=a:2 b:2 bad=0
set -- -ab
while getopts ab o; do echo "joined=$o:$OPTIND"; done
set -- -z
getopts a o
echo "bad=$?"
# The wording of a bad option and of a missing argument is dash's now
# (measured 2026-12-12 at HEAD 585ca9c, fixed 2026-12-15):
#   getopts "" o -a     dash: `Illegal option -a`   bssh: `Illegal option -a`
#   getopts "a:" o -a   dash: `No arg for -a option` bssh: `No arg for -a option`
# Both return 0 and print on stderr, o=? in both. OPTIND is reset so each probe
# starts fresh.
OPTIND=1
getopts "" o -a; echo "empty st=$? o=[$o]"
OPTIND=1
getopts "a:" o -a; echo "missing st=$? o=[$o] arg=[$OPTARG]"
