#!/bin/sh
# kill's status and message for a signal and a pid it cannot use. dash, the
# reference sh on the development host:
#   kill 999999        "No such process"              rc 1
#   kill NOPE          "Illegal number: NOPE"        rc 2
#   kill -s NOPE 1     "invalid signal number or name: NOPE"  rc 2
# bssh now says the same (checked at HEAD a03b4fd). On the alpine container
# (busybox ash, the row 2.1 shell) all three are rc 1 with its own wording,
# so against that reference it still differs: that is why it stays here.
kill 999999 2>/dev/null
echo "pid=$?"
kill NOPE 2>/dev/null
echo "sig=$?"
kill -s NOPE 1 2>/dev/null
echo "s=$?"
