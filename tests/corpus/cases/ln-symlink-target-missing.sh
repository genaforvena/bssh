#!/bin/sh
# `ln -s TARGET LINK` does not open TARGET: it may not exist (a link made
# before its target, or a target on another machine). bssh's machine hint
# used to read every operand of `ln` as a path to open, and refused the
# command with status 1 (`ln: /nope/x: No such file or directory (nope is not
# a machine of alpha: ...)`) without creating the link; dash creates it.
# Fixed 2026-12-22: with -s (or --symbolic, or -sf and other clusters) only
# ln's last operand, the link or its directory, is checked; a hard link still
# checks its source. TestUnknownMachinePlainPath pins both.
#
#   sh ln-symlink-target-missing.sh
#   bssh net ln-symlink-target-missing.sh
#
# Measured 2026-12-22 at HEAD f7cb4ce (dash 0.5.12, one-machine alpha.net):
# dash: ln -s /nope/x dangling -> rc 0, `readlink dangling` = /nope/x;
# bssh was rc 1 with the hint above, no dangling. A hard link (`ln /nope/x h`)
# does open its source, and both shells still fail there (the hint in bssh,
# ln's own line in dash).
d=$(mktemp -d) && cd "$d" || exit 1
ln -s /nope/x dangling
echo "rc=$?"
readlink dangling
echo "readlink-rc=$?"
# One operand: the link is the target's basename here. -t DIR is the only path
# checked, and was refused too before the same fix.
ln -s /nope/y
echo "one-rc=$?"
readlink y
ln -s -t . /nope/z
echo "t-rc=$?"
readlink z
rm -rf "$d"
