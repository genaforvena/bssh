#!/bin/sh
# A trap on CHLD runs for a background child, and a trap set in a function
# applies after it returns (bssh rejects CHLD, and rejects the signal names
# outside a script's top level while a peer repairs trap).
trap 'echo got-chld' CHLD
sleep 0.1 &
wait $!
echo after
f() { trap 'echo f-term' TERM; }
f
kill -TERM $$
echo post
