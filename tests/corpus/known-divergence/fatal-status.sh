#!/bin/sh
# Fatal-error exit status: dash exits 2 for a division by zero and
# `local` outside a function, and 3 for `return` outside one; bssh exits
# 1 for all three (see internal/session/fatal_test.go, which pins bssh's
# codes deliberately). Each runs in a subshell so one line cannot stop
# the rest. The readonly assignment is no longer here: it is 2 in both.
( echo $((1/0)) ); echo "div0=$?"
( local x=1 ); echo "local=$?"
( return 3 ); echo "return=$?"
