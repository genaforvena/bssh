#!/bin/sh
# The status and message for a command that cannot be run. dash says
# `NAME: not found` (127) when NAME does not exist and `NAME: Permission
# denied` (126) when it exists but is not executable, a directory included;
# bssh says `bssh: "NAME": no command` with 127 for all three.
#
# Re-measured 2026-12-12 at HEAD e89e1bd; unchanged.
#
# bssh: 127 127 127
# sh:   127 126 126
nosuchcmd; echo "$?"
: > noexec; chmod -x noexec
./noexec; echo "$?"
/tmp; echo "$?"
