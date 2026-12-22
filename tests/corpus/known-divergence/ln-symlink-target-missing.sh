#!/bin/sh
# `ln -s TARGET LINK` does not open TARGET: it may not exist (a link made
# before its target, or a target on another machine). bssh's machine hint
# reads every operand of `ln` as a path to open, refuses the command with
# status 1 (`ln: /nope/x: No such file or directory (nope is not a machine of
# alpha: ...)`) and creates nothing; dash creates the link and says nothing.
#
#   sh ln-symlink-target-missing.sh
#   bssh net ln-symlink-target-missing.sh
#
# Measured 2026-12-22 at HEAD f7cb4ce (dash 0.5.12, one-machine alpha.net):
# dash: ln -s /nope/x dangling -> rc 0, `readlink dangling` = /nope/x;
# bssh: rc 1 with the hint above, no dangling. A hard link (`ln /nope/x h`)
# does open its source, and both shells fail there (the hint in bssh, ln's
# own line in dash). The hint's own contract (docs/daily-use.md) is for a
# program that "would fail to find the file"; ln -s would not.
d=$(mktemp -d) && cd "$d" || exit 1
ln -s /nope/x dangling
echo "rc=$?"
readlink dangling
echo "readlink-rc=$?"
rm -rf "$d"
