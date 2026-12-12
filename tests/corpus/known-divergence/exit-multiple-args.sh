#!/bin/sh
# `exit` with two arguments: dash and busybox ash exit with the status of
# the first word being invalid or, if it is a number, that number, and say
# nothing. bssh prints `exit cannot take multiple arguments` and exits 1.
# For `exit abc 2` dash exits 2 (Illegal number: abc) and bssh 1.
#
#   sh exit-multiple-args.sh
#   bssh net exit-multiple-args.sh
#
# Measured 2026-12-12 on 8837302.
echo a; exit 1 2; echo b
