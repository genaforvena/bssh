#!/bin/sh
# `source FILE` (the bash spelling of `.`) when FILE cannot be opened: bssh
# prints `source: cannot open FILE: No such file` and -- a special builtin's
# error in a non-interactive shell -- exits 1 without running the rest. sh
# (dash) has no `source` word at all: it is a plain command name,
# `source: not found`, status 127, and the script continues. busybox ash and
# bash --posix both have `source` and stop with status 1 like bssh.
#
#   sh source-failure-status.sh
#   bssh net source-failure-status.sh
#
# Measured 2026-12-12 on 4e53cc9. For `.` (not `source`) bssh and dash agree
# on the message and the missing status; dot-exec-fallback.sh covers the
# PATH fallback.
source /nonexistent/file
echo "after st=$?"
