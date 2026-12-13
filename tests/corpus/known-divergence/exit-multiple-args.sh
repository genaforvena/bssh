#!/bin/sh
# `exit` with more than one argument. sh (dash) and ash read only the first,
# silently; bssh does too. bash --posix, the corpus's default reference,
# refuses with `exit: too many arguments`, and its status after that differs
# by version: 1 in bash 5.2 (exits at the end of the script), 2 in bash 5.3
# (Ubuntu 24.04+, the CI runner). So this cannot be a cases/ entry: run.sh
# compares it against bash --posix and the result would depend on the host's
# bash. Run it under dash, ash or bssh to compare. `exit abc 2` is
# `Illegal number` (2) everywhere.
#
#   sh exit-multiple-args.sh
#   bssh net exit-multiple-args.sh
#
# Measured 2026-12-13: dash and bssh print a and exit 1; bash 5.2.21 exits 1,
# bash 5.3.9 (container) exits 2, both after printing a and the complaint.
echo a; exit 1 2; echo b
