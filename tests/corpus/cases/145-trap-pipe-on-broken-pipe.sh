#!/bin/sh
# A trap on PIPE must not run for the SIGPIPE the kernel delivers when a
# builtin writes into a pipe whose reader has gone: sh ignores SIGPIPE in
# the shell itself, so only the child writing dies of it and the script
# carries on with no trap (dash prints only "after"). bssh used to deliver
# that SIGPIPE to the shell's PIPE trap (T, sometimes after "after"); a
# delivered SIGPIPE is now dropped in PendingSignals. An explicit
# `kill -PIPE $$` is unaffected: untrapped it ends the shell with 141, and
# trapped it runs the trap, as in dash. Moved from
# known-divergence/trap-pipe-on-broken-pipe.sh.
trap 'echo T' PIPE
{ sleep 0.3; echo hi; } | true
echo after
