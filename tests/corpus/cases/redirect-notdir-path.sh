#!/bin/sh
# A redirect whose path runs through an existing file, not a directory:
# `/etc/hostname/y` is ENOTDIR. dash words an output redirect's open error
# as `cannot create FILE: Directory nonexistent` (not Go's "not a
# directory"), and a program's own open keeps its plain line. bssh used to
# print Go's `open FILE: not a directory`; TestRedirectOpenErrorWordsLikeDash
# (internal/session) pins the shell's side, this case the end-to-end one.
echo x > /etc/hostname/y 2>&1
echo "write=$?"
cat /etc/hostname/x 2>&1
echo "read=$?"
