#!/bin/sh
# cd with CDPATH, and cd with HOME unset.
#
# dash searches CDPATH for a plain relative name and prints the directory
# it changed to; bssh ignores CDPATH and the cd fails with status 2. With
# HOME unset both succeed (dash from the passwd entry, bssh likewise).
#
# Re-measured 2026-12-12 at HEAD e89e1bd:
# bssh: cdpath=2 pwd=/tmp/probe nohome=0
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
