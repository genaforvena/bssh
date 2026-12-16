#!/bin/sh
# getopts: OPTIND inside a joined option group, and an unknown option.
#
# dash walks a joined group `-ab` one letter per call and leaves OPTIND at
# 2 until the group is used up (a:2 b:2); bssh does the same. An unknown
# option prints `Illegal option -z` (dash's wording) and returns 0 with o=?.
# bash --posix differs (OPTIND=1 after the first letter, status 1 for the
# unknown option), hence .no-sanity.
#
# Moved from known-divergence 2026-12-16: measured at HEAD on a one-machine
# network against dash 0.5.12, stdout and exit status identical.
#
# The bad-option and missing-argument wording is covered by
# cases/194-getopts-illegal-wording.sh. The missing-argument *status* is not
# here: dash 0.5.12 gives 0 and alpine's 0.5.13.5 gives 1 for
# `getopts a: o -a`, so the corpus reference (0.5.13.5 in CI, row 2.1) would
# disagree.
set -- -ab
while getopts ab o; do echo "joined=$o:$OPTIND"; done
set -- -z
getopts a o
echo "bad=$?"
