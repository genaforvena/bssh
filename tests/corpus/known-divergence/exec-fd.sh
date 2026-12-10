#!/bin/sh
# exec keeps a descriptor, and N>&N / N<&N copy it. bssh today answers
# "unsupported redirect fd: 3" for exec 3> and "unhandled >& arg" for >&3.
exec 3> h
echo via-3 >&3
exec 3>&-
cat h
printf 'abcdef' > rw
exec 4<> rw
read line <&4
echo "read: $line"
printf 'XY' >&4
exec 4>&-
cat rw
echo
