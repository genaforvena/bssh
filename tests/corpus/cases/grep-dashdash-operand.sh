#!/bin/sh
# `--` ends the option scan for an external command too: after it, `-e` is an
# operand (a file name), not an option word bssh may read as a machine.
# bssh once read `-e` after `--` as a path; a word after `--` is an operand
# (3fd8179). grep then reports the missing file itself, rc 2.
printf 'alpha\n' > host.txt
grep -- -e mesh host.txt
echo rc=$?
grep -- -e mesh
echo rc=$?
