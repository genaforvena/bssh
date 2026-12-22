#!/bin/sh
# The word after `sh -c CMD` is $0, not a script sh opens, and a script sh
# cannot open fails with sh's own status 2, even when its directory is named
# like no machine. bssh's unknown-machine hint refused both with status 1
# (the owner's `home sh /me/bssh-test/t08/hd.sh`: `sh: 0: cannot open ...`,
# status 2, against bssh's `bssh: sh: /me/...: No such file or directory
# (me is not a machine of home ...)`, status 1).
#   sh -c 'echo hi' /nope/x.sh    prints hi, status 0
#   sh /nope/x.sh                sh: 0: cannot open /nope/x.sh: No such file, status 2
# The same for a shell that is not sh by name, and for -s, which reads stdin
# and treats the word as $0.
sh -c 'echo hi' /nope/x.sh
echo "c=$?"
bash -c 'echo hi' /nope/x.sh
echo "bash-c=$?"
sh -s /nope/x </dev/null
echo "s=$?"
sh -c 'exit 3' /nope/x.sh
echo "c-exit=$?"
sh -c 'echo $0' /nope/x.sh
echo "c-zero=$?"
sh /nope/x.sh
echo "file=$?"
sh -n /nope/x.sh
echo "n=$?"
# A script named after a non-machine directory that does exist.
mkdir sub
echo 'echo from-sub' > sub/s.sh
sh sub/s.sh
echo "sub=$?"
