#!/bin/sh
# A trap on a signal outside the eight classic ones (USR1, PIPE, WINCH) is
# accepted and runs when the signal arrives, as in sh. Regression for a8c4906:
# bssh used to say "trap: USR1: invalid signal specification" and exit 2.
trap 'echo got-usr1' USR1
kill -USR1 $$
echo after-usr1
trap 'echo got-pipe' PIPE
kill -PIPE $$
echo after-pipe
trap 'echo got-winch' WINCH
kill -WINCH $$
echo after-winch
