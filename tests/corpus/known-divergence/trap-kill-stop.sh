#!/bin/sh
# `trap CMD STOP` and `trap '' STOP` are accepted and listed, but SIGSTOP
# cannot be caught or ignored: the references stop the process and need an
# outside SIGCONT. bssh runs the trap (and the ignore) and carries on.
# Kept out of cases/ because a stopped reference cannot be resumed by the
# harness: `trap "echo s" STOP; kill -STOP $$; echo after` prints the trap
# and `after` (0) in bssh, and stops dash and bash at the kill.
#
#   sh trap-kill-stop.sh
#   bssh net trap-kill-stop.sh
trap "echo stop-trap" STOP
kill -STOP $$
echo "after-stop=$?"
trap '' STOP
kill -STOP $$
echo "after-ignored-stop=$?"
echo end
