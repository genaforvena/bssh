#!/bin/sh
# `trap CMD KILL` and `trap '' KILL` are accepted, but SIGKILL cannot be
# caught or ignored: `kill -9 $$` still ends the shell with 137.
# bssh ran the trap (and the ignore) and carried on with 0.
trap "echo kill-trap" KILL
kill -9 $$
echo "after-kill=$?"
