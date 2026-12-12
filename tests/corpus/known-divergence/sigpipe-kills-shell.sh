#!/bin/sh
# The shell must not die of SIGPIPE when a builtin writes into a pipe whose
# reader has gone: only the child writing gets the signal, and the shell
# ignores SIGPIPE. In dash this loop finishes; bssh at HEAD 2690b45 is
# killed by SIGPIPE (status 141) partway through, losing everything after.
# One pipeline alone is a race (bssh dies about half the time); the loop
# makes it certain.
#
# bssh: (killed by SIGPIPE, status 141, no output)
# sh:   done i=200
i=0
while [ $i -lt 200 ]; do
	i=$((i + 1))
	echo hi | false
done
echo "done i=$i"
