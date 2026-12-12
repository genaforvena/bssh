#!/bin/sh
# `exit` with more than one argument. sh (dash) and ash read only the first,
# silently; bssh now does too (it used to say `exit cannot take multiple
# arguments`, bash's wording, with status 1). The corpus's default reference,
# bash --posix, still refuses: `exit: too many arguments`, status 1, and it
# does not exit, so this cannot be a cases/ entry -- run.sh compares it against
# bash --posix and would see the stderr/status difference. Run it under dash,
# ash or bssh to compare. exit abc 2 is `Illegal number` (2) everywhere.
#
#   sh exit-multiple-args.sh
#   bssh net exit-multiple-args.sh
#
# Measured 2026-12-12 on 8ed52d8: dash and bssh print a and exit 1; bash
# --posix prints a, complains, and exits 1 at the end of the script.
echo a; exit 1 2; echo b
