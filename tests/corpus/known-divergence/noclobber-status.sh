#!/bin/sh
# A `>` redirect to an existing file under noclobber (`set -C`): both shells
# refuse and keep the file, but the status and the message differ.
#
# dash: `cannot create FILE: File exists`, status 2.
# bssh at HEAD 6310d64: `open FILE: file already exists`, status 1.
# A script checking `$?` after a failed redirect sees a different code.
#
# bssh: clobber=1
# sh:   clobber=2
set -C
echo a > nc.txt
echo b > nc.txt 2>/dev/null
echo "clobber=$?"
cat nc.txt
