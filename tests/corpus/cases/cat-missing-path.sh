#!/bin/sh
# `cat` on a missing ordinary path: the program's own line, unedited by bssh
# (usage class 2ab9e1a6). A path under a first element that exists (/etc,
# /tmp) is an ordinary path, not a machine name, so bssh adds no hint; a
# one-element path that is no machine gets none either (#1100, as
# ls-missing-path.sh checks for ls). stderr is folded in because the
# comparison is stdout and status only.
cat /etc/definitely_missing_xyz 2>&1
echo "etc=$?"
cat /tmp/definitely_missing_xyz 2>&1
echo "tmp=$?"
cat /nosuch_xyz_plainpath 2>&1
echo "plain=$?"
cat "$HOME/bssh-test/nosuchfile.txt" 2>&1
echo "home=$?"
