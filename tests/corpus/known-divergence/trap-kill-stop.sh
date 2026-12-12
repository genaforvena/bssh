#!/bin/sh
# `trap CMD KILL` (and `trap '' KILL`): SIGKILL cannot be caught, so dash,
# bash --posix and busybox ash accept the trap (status 0, listed by `trap`)
# but still die when it is sent: `kill -9 $$` ends the script with 137.
# bssh runs the trap, and the ignore, and carries on, so the script reaches
# the end with 0. The acceptance and the listing match; only the delivery
# differs.
#
#   sh trap-kill-stop.sh
#   bssh net trap-kill-stop.sh
#
# Measured 2026-12-12 on 8ed52d8 (bssh), dash 0.5.12, bash --posix, ash
# (alpine:3): all three print the first two lines then die 137, bssh prints
# all of them and exits 0.
#
# SIGSTOP is the same divergence, kept out of the script because the
# references stop and need an outside SIGCONT: `trap "echo s" STOP;
# kill -STOP $$; echo after` prints the trap and `after` (0) in bssh, and
# stops dash and bash at the kill.
trap "echo kill-trap" KILL; echo "trap-kill=$?"
echo before-kill
kill -9 $$
echo "after-kill=$?"
trap '' KILL
kill -9 $$
echo "after-ignored-kill=$?"
echo end
