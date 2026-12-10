#!/bin/sh
# An assignment prefix before a special builtin (here `:`) stays set
# afterwards, as POSIX says; bssh keeps the old value.
#
#   sh: new     bssh: old
x=old
x=new :
echo "$x"
