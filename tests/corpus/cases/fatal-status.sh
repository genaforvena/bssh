#!/bin/sh
# Fatal-error exit status: `return` outside a function was 3 in dash and 1
# in bssh; bssh now exits with the status too (`d1d045c`), so this script
# agrees with dash and is kept as its record. A division by zero is not here:
# dash and bssh both exit 2 with the same message (TestArithmErrorSaysWhere).
# Each runs in a subshell so one line cannot stop the rest. `local` outside a function is
# not here either: dash, ash and bssh all exit 2, with no line after it run.
# bash --posix is the odd one there (it carries on), which is why it is not a
# cases/ entry: run.sh compares against it by default.
( return 3 ); echo "return=$?"
