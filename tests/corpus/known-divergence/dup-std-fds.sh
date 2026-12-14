#!/bin/sh
# `>&N` and `<&N` name descriptor 0, 1 or 2, and a std descriptor can be the
# source of a copy onto a higher one. dash and bash accept all of these:
# `echo hi 2>&0` writes hi through stdin, `echo hi >&0` writes there and
# succeeds, `exec 3>&1` then `echo via-3 >&3` works, and `exec 0<&1` makes 0 a
# copy of 1. bssh says `unhandled >& arg: "0"` for the first two,
# `3: Bad file descriptor` for the third and `unhandled <& arg: "1"` for the
# fourth.
#
#   sh dup-std-fds.sh
#   bssh net dup-std-fds.sh
#
# bssh: unhandled >& arg: "0" (st=1); 3: Bad file descriptor, via-3 still
#       printed (st=0); unhandled <& arg: "1"
# sh:   hi, hi, via-3, x= (st=0 each)
echo hi 2>&0
echo hi >&0
exec 3>&1
echo via-3 >&3
exec 0<&1
read x
echo "x=$x"
