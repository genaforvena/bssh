#!/bin/sh
# A trap on CHLD runs for a background child (bssh rejects CHLD:
# "trap: CHLD: invalid signal specification"). The function-trap half below
# now works after ebe9f7e; kept here because the file as a whole still
# diverges on CHLD.
trap 'echo got-chld' CHLD
sleep 0.1 &
wait $!
echo after
f() { trap 'echo f-term' TERM; }
f
kill -TERM $$
echo post
