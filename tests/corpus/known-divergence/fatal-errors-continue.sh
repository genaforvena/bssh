#!/bin/sh
# Fatal errors that do NOT continue in dash or bash, but bssh continues:
# verified 2026-12-11 at HEAD 1486e76, 3 runs each, stable (probe rebuilt
# from HEAD, one-machine scratch net). Exit codes differ between dash (2)
# and bash (1 or 2); fatality is what bssh gets wrong.
#   readonly x=1; x=2        dash exit 2, bash exit 1, both silent after;
#                            bssh continues, prints after x=1, exit 0
#   echo $((1/0))            same: both abort; bssh prints rc=1, exit 0
#   echo $((1%0))            same: both abort; bssh prints "after", exit 0
#   . /nonexist_xyz.sh       same: both abort; bssh continues, exit 0
#   return 3 (top level)     dash exit 3, bash exit 2; bssh continues (rc=1)
# `wait 999999` is the non-fatal cousin: dash/bash rc=127, bssh rc=1.
# Sibling: special-builtin-fatality.sh (exit abc / set -Z / set -o badname).
echo before
readonly x=1
x=2
echo after x=$x
