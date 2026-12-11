#!/bin/sh
# Fatal-error exit status: dash exits 2 for a division by zero and
# 3 for `return` outside a function; bssh exits 1 for both (see
# internal/session/fatal_test.go, which pins bssh's codes deliberately).
# Each runs in a subshell so one line cannot stop the rest. `local` outside
# a function is no longer here: dash, ash and bssh all exit 2, with no
# line after it run. bash --posix is the odd one there (it carries on),
# which is why it is not a cases/ entry: run.sh compares against it by
# default.
( echo $((1/0)) ); echo "div0=$?"
( return 3 ); echo "return=$?"
