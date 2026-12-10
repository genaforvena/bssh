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
wait "$p" 2>/dev/null
# The status of wait on a killed child differs between shells (dash says 0
# after a TERM trap, bash 143), so only that the child is gone is compared.
kill -0 "$p" 2>/dev/null && echo "child alive" || echo "child gone"
