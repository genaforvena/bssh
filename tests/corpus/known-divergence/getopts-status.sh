#!/bin/sh
# getopts: OPTIND inside a joined option group, and an unknown option.
#
# dash walks a joined group `-ab` one letter per call and leaves OPTIND at
# 2 until the group is used up (a:2 b:2); an unknown option prints
# "Illegal option -z" and returns 0 with o=? (no leading colon), then 1 on
# the next call. bssh at HEAD 8bacb08 reports OPTIND=1 for the first letter
# of the group and returns 1 for the unknown option at once.
#
# bssh: joined=a:1 b:2 bad=1
# sh:   joined=a:2 b:2 bad=0
set -- -ab
while getopts ab o; do echo "joined=$o:$OPTIND"; done
set -- -z
getopts a o
echo "bad=$?"
# The wording of a bad option and of a missing argument also differs,
# measured 2026-12-12 at HEAD 585ca9c (dash 0.5.12):
#   getopts "" o -a     dash: `Illegal option -a`   bssh: `getopts: illegal option -- "a"`
#   getopts "a:" o -a   dash: `No arg for -a option` bssh: `getopts: option requires an argument -- "a"`
# Both return 0 and print on stderr; for the missing argument dash sets
# o=? and bssh o=:. OPTIND is reset so each probe starts fresh.
OPTIND=1
getopts "" o -a; echo "empty st=$? o=[$o]"
OPTIND=1
getopts "a:" o -a; echo "missing st=$? o=[$o] arg=[$OPTARG]"
