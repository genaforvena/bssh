#!/bin/sh
# ulimit is a builtin: -f is the file size in 512-byte blocks and the default
# resource, -H and -S pick the hard or soft limit, and a set with neither
# changes both. bssh used to answer "unsupported builtin" with status 2.
ulimit -n >/dev/null
echo "rc=$?"
ulimit -f 100
echo "f=$(ulimit -f) H=$(ulimit -H -f)"
ulimit -f
ulimit -S -f 50
echo "S=$(ulimit -S -f) H=$(ulimit -H -f)"
ulimit -c 0
ulimit -t unlimited
echo "c=$(ulimit -c) t=$(ulimit -t)"
