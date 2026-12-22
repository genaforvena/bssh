#!/bin/sh
# `ls` on a missing ordinary path: the program's own line, unedited by bssh
# (usage class f1aeaf93, `ls /etc/definitely-missing-xyz`). A path under a
# first element that exists (/etc, /usr) is an ordinary path, not a machine
# name, so bssh adds no hint; a one-element path that is no machine gets none
# either (#1100, README's `cat /nosuch_xyz`). stderr is folded in because the
# comparison is stdout and status only.
# no-sanity: bash --posix's ls words this line differently from dash's.
ls /etc/definitely_missing_xyz 2>&1
echo "etc=$?"
ls /nosuch_xyz_plainpath 2>&1
echo "plain=$?"
