# kill of a finished background job that was not waited for: dash fails both
# the TERM (rc 1) and the -0 check, and does not silently succeed on an id
# whose process is gone. stderr is dropped: the message differs between the
# reference shells (dash "No such process", bash "(PID) - No such process")
# and is known-divergence/kill-finished-job-message.sh for bssh.
sleep 0 &
p=$!
sleep 1
kill "$p" 2>/dev/null; echo "term rc=$?"
kill -0 "$p" 2>/dev/null; echo "zero rc=$?"
wait 2>/dev/null
echo done
