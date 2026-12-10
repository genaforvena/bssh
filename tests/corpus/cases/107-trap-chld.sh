# A trap on CHLD runs when a background job ends, and a trap set in a
# function applies after it returns.
trap 'echo got-chld' CHLD
sleep 0.1 &
wait $!
echo after
f() { trap 'echo f-term' TERM; }
f
kill -TERM $$
echo post
