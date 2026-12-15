#!/bin/sh
# `unalias` is dash's: options are read left to right until the first operand
# or --, -a clears every alias and ends the builtin, an unknown option is
# `Illegal option -X` with status 2, and each name is removed in turn, a
# missing one `unalias: NAME not found` with status 1. `alias NAME` for a
# missing name is status 1 too. The messages go to stderr and name the line,
# which differs between shells, so only statuses are printed. The -az/-za
# order is dash's alone (bash --posix rejects -az): TestUnaliasMatchesDash
# covers it.
#
#   sh 188-unalias.sh
#   bssh net 188-unalias.sh
alias q=ls
unalias nosuch 2>/dev/null; echo 1=$?
unalias -z 2>/dev/null; echo 2=$?
alias q >/dev/null 2>&1; echo 4=$?
unalias q; echo 5=$?
alias q >/dev/null 2>&1; echo 6=$?
alias q=ls
unalias -- -a 2>/dev/null; echo 9=$?
alias q >/dev/null 2>&1; echo 10=$?
unalias -a; echo 11=$?
alias q >/dev/null 2>&1; echo 12=$?
unalias - 2>/dev/null; echo 13=$?
