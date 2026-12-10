# wait on one pid gives that job's status; $! is the last background pid.
(sleep 0.05; exit 3) &
p1=$!
(sleep 0.05; exit 0) &
p2=$!
wait "$p1"
echo "p1: $?"
wait "$p2"
echo "p2: $?"
true &
wait
echo "all: $?"
