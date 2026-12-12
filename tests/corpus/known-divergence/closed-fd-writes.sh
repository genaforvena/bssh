#!/bin/sh
# A write to a closed descriptor.
#
# dash reports the failure: `echo x >&-` is "echo: I/O error" with status 1,
# `printf` the same, `cat <&-` is "Bad file descriptor", and a write to a
# closed extra descriptor (`exec 3>&-; echo x >&3`) is "3: Bad file
# descriptor" with status 2. bssh at HEAD 29aa991 silently succeeded on all
# of them (status 0) and named a closed extra descriptor as
# `unhandled >& arg: "3"` with status 1; since bf0948d the closed extra
# descriptor fails with dash's message and status. Re-measured 2026-12-12.
#
# bssh: echo-closed=0 printf-closed=0 cat-closed=0 st=2
# sh:   echo-closed=1 printf-closed=1 cat-closed=1 st=2 (I/O error,
#       Bad file descriptor)
echo x >&-
echo "echo-closed=$?"
printf y >&-
echo "printf-closed=$?"
cat <&-
echo "cat-closed=$?"
exec 3>&-
echo z >&3
echo "st=$?"
echo after
