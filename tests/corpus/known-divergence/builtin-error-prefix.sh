#!/bin/sh
# dash prefixes a builtin's error with "$0: line:", so a script and -c
# both say where the error was:
#   dash /tmp/sp.sh       -> /tmp/sp.sh: 2: shift: can't shift that many
#   dash -c 'shift 5'     -> dash: 1: shift: can't shift that many
# bssh prints the message alone ("shift: can't shift that many") from the
# shared errf path in shellquirk/mvdan/interp, which has no position.
# bash --posix uses "file: line n:" instead, so this is not a corpus case.
# Same for ulimit, `[ 1 -eq x ]` ("Illegal number") and kill.
# Fixing it means threading the script name and line into every errf site.
set a
shift 5
echo "rc=$?"
