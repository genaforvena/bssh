#!/bin/sh
# Fatal-error exit status: dash exits 3 for `return` outside a function;
# bssh exits 1 (see internal/session/fatal_test.go, which pins bssh's codes
# deliberately). A division by zero is no longer here: dash and bssh both
# exit 2 with the same message (TestArithmErrorSaysWhere). Each runs in a
# subshell so one line cannot stop the rest. `local` outside a function is
# not here either: dash, ash and bssh all exit 2, with no line after it run.
# bash --posix is the odd one there (it carries on), which is why it is not a
# cases/ entry: run.sh compares against it by default.
( return 3 ); echo "return=$?"
