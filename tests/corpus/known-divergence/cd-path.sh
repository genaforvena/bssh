#!/bin/sh
# cd with CDPATH, and cd with HOME unset.
#
# dash searches CDPATH for a plain relative name and prints the directory
# it changed to; bssh at HEAD 8bacb08 ignores CDPATH and fails. With HOME
# unset, dash's cd still succeeds (it uses the passwd entry), bssh says
# "empty directory path" and fails.
#
# bssh: cdpath=1 pwd=/tmp/probe nohome=1
# sh:   cdpath=0 pwd=/<tmp>/cd/a nohome=0
mkdir -p /tmp/probe/cd/a
cd /tmp/probe
CDPATH=/tmp/probe/cd
cd a
echo "cdpath=$? pwd=$(pwd)"
cd /tmp/probe
unset HOME
cd
echo "nohome=$?"
