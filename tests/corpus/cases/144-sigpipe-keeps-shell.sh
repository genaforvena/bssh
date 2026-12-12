#!/bin/sh
# The shell must not die of SIGPIPE when a builtin writes into a pipe whose
# reader has gone: only the child writing gets the signal, and the shell
# ignores it. bssh was killed by it (status 141) until aa1d240; dash, busybox
# ash and bash --posix all finish the loop. One pipeline alone is a race, so
# the loop makes it certain. Moved from known-divergence/sigpipe-kills-shell.sh.
i=0
while [ $i -lt 200 ]; do
	i=$((i + 1))
	echo hi | false
done
echo "done i=$i"
