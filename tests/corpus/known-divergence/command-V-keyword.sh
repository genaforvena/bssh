#!/bin/sh
# `command -V`/`-v` know keywords and say when a builtin is special:
#   if is a shell keyword      (bssh: not found, 127)
#   set is a special shell builtin   (bssh: set is a shell builtin)
# bssh only asks its builtin table and the path, so keywords are missed and
# special builtins look ordinary. Found by breaker 2026-12-11 at 535ef2f.
command -V if
echo "rc=$?"
command -v if
echo "rc=$?"
command -V !
echo "rc=$?"
command -V set
echo "rc=$?"
command -V nosuch_xyz
echo "rc=$?"
