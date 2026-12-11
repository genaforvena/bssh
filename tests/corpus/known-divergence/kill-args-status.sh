#!/bin/sh
# kill's status and message for a signal and a pid it cannot use. dash, the
# reference sh on the development host:
#   kill 999999        "No such process"              rc 1
#   kill NOPE          "Illegal number: NOPE"        rc 2
#   kill -s NOPE 1     "invalid signal number or name: NOPE"  rc 2
# bssh (HEAD 498b750):
#   kill 999999        "999999: no such job"         rc 1
#   kill NOPE          "NOPE: no such job"           rc 1
#   kill -s NOPE 1     "NOPE: invalid signal specification"  rc 1
# On the alpine container (busybox ash, the row 2.1 shell) all three are rc 1
# with its own wording, so this is not a corpus case against that reference.
# TestKillNoSuchJob pins bssh's 999999 wording and must change with the fix.
kill 999999 2>/dev/null
echo "pid=$?"
kill NOPE 2>/dev/null
echo "sig=$?"
kill -s NOPE 1 2>/dev/null
echo "s=$?"
