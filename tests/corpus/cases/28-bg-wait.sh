# Background jobs: $! is a pid, wait gives the job's status, and a later
# wait on the same job still succeeds.
sleep 0.05 &
pid=$!
[ -n "$pid" ] && echo "pid set"
wait "$pid"
echo "wait status $?"
( exit 3 ) &
wait $!
echo "second wait $?"
{ echo bg-out; exit 7; } &
wait $!
echo "third wait $?"
echo "bg-out" >/dev/null
false &
wait $! || echo "false job failed"
