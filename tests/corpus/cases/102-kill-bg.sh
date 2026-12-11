# kill on a background job's pid ($!): -0 checks it, then TERM ends it.
# The job's status after wait differs between shells (dash 143 after TERM,
# bash 0 under a trap), so only that it is gone is compared.
sleep 5 &
p=$!
kill -0 "$p"
echo "zero rc=$?"
kill "$p"
echo "term rc=$?"
wait "$p" 2>/dev/null
kill -0 "$p" 2>/dev/null && echo "child alive" || echo "child gone"
