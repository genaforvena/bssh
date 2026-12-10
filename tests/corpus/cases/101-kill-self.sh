# kill with the shell's own pid: -0 checks it (always there), and a signal
# with a trap runs the trap and the script carries on.
kill -0 $$
echo "zero rc=$?"
trap 'echo got-term' TERM
kill -TERM $$
echo after
# A background job is still killed and waited for as usual.
sleep 5 &
p=$!
kill -0 "$p"
echo "child rc=$?"
kill "$p"
wait "$p"
echo "wait rc=$?"
