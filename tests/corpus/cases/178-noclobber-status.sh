#!/bin/sh
# A `>` redirect to an existing file under noclobber (`set -C`): the shell
# refuses, keeps the file, and the status after it is 2.
#
# dash and bssh: `cannot create FILE: File exists`, status 2.
# bash --posix:  `FILE: cannot overwrite existing file`, status 1.
#
# So the sanity run (dash vs bash --posix) skips this case, see the
# .no-sanity marker beside it; against bssh it must pass.
#
# bssh: clobber=2
# sh:   clobber=2
set -C
echo a > nc.txt
echo b > nc.txt 2>/dev/null
echo "clobber=$?"
cat nc.txt
