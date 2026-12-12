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
