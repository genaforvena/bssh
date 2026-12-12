#!/bin/sh
# A builtin's write that fails after the open succeeded: the shell must
# report it and make the builtin exit 1.
#
# /dev/full accepts the open and fails every write with ENOSPC. dash says
# "printf: I/O error" / "echo: I/O error" and sets $? to 1, for stdout and
# for a descriptor above 2. bssh at HEAD 22135a0 drops the write error and
# reports success (status 0) in every case. The same loss shows on a closed
# descriptor (see closed-fd-writes.sh).
#
# bssh: printf-full=0 echo-full=0 exec3-full=0
# sh:   printf-full=1 echo-full=1 exec3-full=1 (I/O error on each)
printf x > /dev/full
echo "printf-full=$?"
echo y 3>/dev/full >&3
echo "echo-full=$?"
exec 3>/dev/full
echo z >&3
echo "exec3-full=$?"
exec 3>&-
