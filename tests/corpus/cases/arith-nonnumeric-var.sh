#!/bin/sh
# A variable's value in $(( )) that is not a number at all: dash says
# `Illegal number: abc` and exits 2 with nothing on stdout; busybox ash and
# bash --posix read it as 0 and carry on. bssh follows dash (2f0f2a0), so it
# agrees with dash and differs from the other two. Kept out of cases/
# because the references disagree.
#
#   sh arith-nonnumeric-var.sh
#   bssh net arith-nonnumeric-var.sh
#
# Measured 2026-12-12 at HEAD in alpine:latest and on the host: dash 2,
# busybox ash 0 (`0`, `st=0`), bash --posix 0.
x=abc
echo $((x)); echo "st=$?"
