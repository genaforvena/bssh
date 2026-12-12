#!/bin/sh
# A trapped signal while the shell waits for a child: in dash the signal
# interrupts `wait`, the trap runs with $? = 138 (128+USR1), and `wait`
# itself returns 138; in bssh the trap runs afterward with $? = 0 and `wait`
# returns 0, as if the child had finished normally. The child sleeps 0.3s so
# the signal (at 0.1s) always arrives first.
#
# bssh: usr1-during-wait st=0 / wait=0
# sh:   usr1-during-wait st=138 / wait=138
trap 'echo usr1-during-wait st=$?' USR1
sleep 0.3 & p=$!
(sleep 0.1; kill -USR1 $$) &
wait $p; echo "wait=$?"
