#!/bin/sh
# `wait PID` for a process that is not a child: sh (dash) and busybox ash say
# nothing and return 127; bssh prints
#   FILE: 1: wait: pid 999999 is not a child of this shell
# (the bash message, with dash's FILE: LINE prefix) and returns 127.
# bash --posix prints the same message as bssh. The status matches; only
# the message differs. wait-job-status.sh covers the status (and drops
# stderr).
#
#   sh wait-nonchild-message.sh
#   bssh net wait-nonchild-message.sh
#
# Measured 2026-12-12 on 4e53cc9.
wait 999999
echo "st=$?"
