#!/bin/sh
# An arithmetic parse error inside a compound that runs in a subshell
# (a ( ) group, a pipeline element, or a command substitution) ends the
# whole bssh script; dash prints it, ends only that subshell, and carries
# on. Found by builder 2026-12-16 at HEAD (dash 0.5.12); the ( ) case is
# arith-subshell-fatal.sh's, extended here to the other subshell forms.
#
#   ( echo $((1 +)) ); echo after
#     dash: error line, then `after 2`, exit 0
#     bssh: error line only, exit 2
#   echo $((1 +)) | cat; echo after
#     dash: error line, then `after 0`, exit 0
#     bssh: error line only, exit 2
#   y=$( echo $((1 +)) ); echo after
#     dash: error line, then `after 2`, exit 0
#     bssh: error line only, exit 2
#
# A runtime error (1/0) in the same places is not fatal in either shell,
# and at top level both shells end on the parse error, so only these
# nested parse errors differ. In bssh the subshell's error comes back to the
# parent shell as its own (the parent expansion fails, or the subshell's exit
# state is copied back), so the parent exits too; dash ends only the subshell.
#
#   dash arith-subshell-continues.sh
#   bssh net arith-subshell-continues.sh
( echo $((1 +)) ); echo after $?
echo $((1 +)) | cat; echo after-pipe $?
y=$( echo $((1 +)) ); echo after-assign $? y=[$y]
