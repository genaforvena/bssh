# kill of a finished background job that was not waited for: dash reports
# "No such process", fails the TERM (rc 1) and the -0 check, and does not
# silently succeed on a fake id.
sleep 0 &
p=$!
sleep 1
kill "$p" 2>&1 | sed 's/.*kill:/kill:/'
echo "term rc=$?"
kill -0 "$p" 2>&1 | sed 's/.*kill:/kill:/'
echo "zero rc=$?"
wait 2>/dev/null
