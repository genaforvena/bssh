#!/bin/sh
# A builtin's write that fails after the open succeeded: the shell must
# report it and make the builtin exit 1.
#
# /dev/full accepts the open and fails every write with ENOSPC. dash says
# "printf: I/O error" / "echo: I/O error" (quoted: `dash: 3: printf: printf:
# I/O error`, the builtin's own name twice) and sets $? to 1, for stdout,
# for a descriptor above 2, for a group redirect and inside $(...). bssh at
# HEAD 8bacb08 dropped the write error and reported success (status 0) in
# every case; a command's own write error (ls) is kept.
#
# Fixed 2026-12-14 (d8db34c): the status and stdout now match dash, and
# cases/179-builtin-write-error.sh covers them. What is left is the stderr
# wording: dash prints the builtin's name twice (`printf: printf: I/O
# error`, once from the write error, once from the shell's prefix), and
# bssh prints it once. The same loss shows on a closed descriptor (see
# closed-fd-writes.sh).
#
# bssh: printf-full=1 echo-full=1 exec3-full=1 group-full=1 cmdsub-full=1
# sh:   printf-full=1 echo-full=1 exec3-full=1 group-full=1 cmdsub-full=1
printf x > /dev/full
echo "printf-full=$?"
echo y 3>/dev/full >&3
echo "echo-full=$?"
exec 3>/dev/full
echo z >&3
echo "exec3-full=$?"
exec 3>&-
{ echo a; } > /dev/full
echo "group-full=$?"
x=$(printf y > /dev/full)
echo "cmdsub-full=$?"
