#!/bin/sh
# A trap on PIPE must not run for the SIGPIPE the kernel sends when a builtin
# writes into a pipe whose reader has gone: sh ignores SIGPIPE in the shell
# itself, so only the child writing dies of it and the script carries on with
# no trap. bssh (HEAD ead57a1) delivers the SIGPIPE to the shell, so the trap
# runs, sometimes before "after" and sometimes after it.
#
# bssh: T then after (or after then T)
# sh:   after
trap 'echo T' PIPE
{ sleep 0.3; echo hi; } | true
echo after
