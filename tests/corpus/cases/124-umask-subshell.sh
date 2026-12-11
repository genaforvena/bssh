#!/bin/sh
# A umask set in a subshell, a command substitution or a pipeline element
# stays there: the parent's mask, and what the next command inherits, are
# unchanged. bssh used to crash on the subshell case and leak the mask from
# the others.
umask 022
( umask 077 )
echo "sub=$(umask)"
x=$(umask 077; umask)
echo "cmd=$x now=$(umask)"
umask 077 | cat
echo "pipe=$(umask)"
( touch f )
ls -l f | cut -c1-10
