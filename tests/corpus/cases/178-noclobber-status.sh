#!/bin/sh
# A `>` redirect to an existing file under noclobber (`set -C`): both shells
# refuse, keep the file and give status 2, but the message differs.
#
# dash: `cannot create FILE: File exists`, status 2.
# bssh: `open FILE: file already exists`, status 2.
# The status now matches; the message is what keeps this out of cases/.
#
# bssh: clobber=2
# sh:   clobber=2
set -C
echo a > nc.txt
echo b > nc.txt 2>/dev/null
echo "clobber=$?"
cat nc.txt
