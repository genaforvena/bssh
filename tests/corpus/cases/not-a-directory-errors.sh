#!/bin/sh
# A path component that is a plain file: programs say `Not a directory`
# (ENOTDIR). cd's own wording is covered by cd-path.sh.
: > plainfile
wc -l plainfile/x 2>&1; echo status=$?
cat plainfile/x 2>&1; echo status=$?
ls plainfile/x 2>&1; echo status=$?
[ -f plainfile/x ] 2>&1; echo status=$?
