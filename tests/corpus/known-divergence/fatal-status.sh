#!/bin/sh
# Fatal-error exit status: dash exits 2 for a readonly assignment, a
# division by zero, `local` outside a function and `return` outside a
# function; bssh exits 1 (and 1 for `return`, dash 3). Each runs in a
# subshell so one line cannot stop the rest.
( readonly r=1; r=2 ); echo "readonly=$?"
( echo $((1/0)) ); echo "div0=$?"
( local x=1 ); echo "local=$?"
( return 3 ); echo "return=$?"
