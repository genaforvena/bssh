#!/bin/sh
# cd with CDPATH, cd with HOME unset, and cd - with OLDPWD unset.
#
# Fixed 2026-12-14 (8780375): bssh searches CDPATH and echoes the hit as dash
# does, takes HOME from the passwd entry when unset, and `cd -` without
# OLDPWD stays put with status 0.
#
# The sanity run skips this case (see the .no-sanity marker): bash --posix
# fails `cd` with HOME unset and `cd -` with OLDPWD unset, so it disagrees
# with dash on purpose. Against bssh it must pass.
mkdir -p /tmp/probe/cd/a
cd /tmp/probe
CDPATH=/tmp/probe/cd
cd a
echo "cdpath=$? pwd=$(pwd)"
cd /tmp/probe
unset HOME
cd
echo "nohome=$?"
# `cd -` when OLDPWD was never set, measured 2026-12-12 at HEAD 585ca9c:
# dash (and bash --posix) print the current directory and stay, status 0;
# bssh says `cd: can't cd to ` with status 2. With OLDPWD set all agree.
unset OLDPWD
cd -
echo "dashdash=$?"
