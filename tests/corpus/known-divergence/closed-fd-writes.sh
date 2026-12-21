#!/bin/sh
# A write to a closed descriptor.
#
# dash reports the failure: `echo x >&-` is "echo: I/O error" with status 1,
# `printf` the same, `cat <&-` is "Bad file descriptor", and a write to a
# closed extra descriptor (`exec 3>&-; echo x >&3`) is "3: Bad file
# descriptor" with status 2. bssh at HEAD 29aa991 silently succeeded on all
# of them (status 0) and named a closed extra descriptor as
# `unhandled >& arg: "3"` with status 1; since bf0948d the closed extra
# descriptor fails with dash's message and status. Re-measured 2026-12-21 at
# HEAD 3c81b2f: the write side matches dash now (echo-closed=1,
# printf-closed=1, st=2), and only a CHILD given a closed stdin differs.
#
# bssh: echo-closed=1 printf-closed=1 cat-closed=0 st=2
# sh:   echo-closed=1 printf-closed=1 cat-closed=1 st=2 (I/O error,
#       Bad file descriptor)
#
# Closed stdin: interp's redir of `<&-` sets the shell's stdin to nil, and
# a child started with a nil Stdin gets /dev/null from os/exec, not a closed
# descriptor. So `cat <&-` reads an empty /dev/null and exits 0, `wc -l <&-`
# prints 0 and exits 0, `head -1 <&-` exits 0, where dash's child gets EBADF
# on every read and exits 1 ("cat: -: Bad file descriptor"). The shell's own
# `read x <&-` fails on both (status 1). `exec 0<&-` is the same hole with a
# lasting close: `cat-after-exec=0 wc-after-exec=0` in bssh against
# `cat-after-exec=1 wc-after-exec=1` in dash (the child still sees
# /dev/null). The write side has closedWriter (EBADF); the input side has no
# counterpart. Written up in
# .mishe-tauftauf/artifacts/breaker/closed-stdin-child.md (2026-12-21).
echo x >&-
echo "echo-closed=$?"
printf y >&-
echo "printf-closed=$?"
cat <&-
echo "cat-closed=$?"
wc -l <&-
echo "wc-closed=$?"
head -1 <&-
echo "head-closed=$?"
exec 3>&-
echo z >&3
echo "st=$?"
echo after
exec 0<&-
echo "exec-in=$?"
cat
echo "cat-after-exec=$?"
wc -l
echo "wc-after-exec=$?"
read x
echo "read-after-exec=$?"
