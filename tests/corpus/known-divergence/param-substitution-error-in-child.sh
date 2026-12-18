#!/bin/sh
# A `Bad substitution` (or any parameter-expansion parse error) inside a
# CHILD of the line -- a ( ) group, a pipeline element, a command
# substitution -- ends only that child in dash; bssh ends the whole script
# at it and exits 2. The same class as arith-subshell-continues.sh, for the
# parameter-expansion error rather than the arithmetic one. Found by
# breaker 2026-12-18 at HEAD 520d39b (dash 0.5.12, one-machine network).
#
#   ( echo ${a b} ); echo after       dash: error, then `after`, exit 0
#                                    bssh: error only, exit 2
#   echo ${a b} | cat; echo after     dash: error, then `after`
#                                    bssh: error only, exit 2
#   x=$(echo ${a b}); echo after      dash: error, then `after`
#                                    bssh: error only, exit 2
#
# At top level both shells end on it (`echo ${a b}; echo after` prints no
# `after` in either), so only the child forms differ.
#
# Measured again 2026-12-18 at HEAD ecbc460: the cause is not where the error
# is raised but WHEN. dash's PARSER accepts `${a b}` (`dash -n` exits 0) and
# rejects it at expansion time, in whichever process expands it: a child's
# error ends only that child, while at top level the shell itself comes to an
# end (status 2). bssh's parser rejects it while reading the line
# (`paramExpErr`, syntax/parser.go), so no command on that line runs and no
# child exists to fail alone. Fixing it means making the bad parameter name a
# run-time error in the expander, not a parse error.
#
#   dash param-substitution-error-in-child.sh
#   bssh net param-substitution-error-in-child.sh
( echo ${a b} ); echo after $?
echo ${a b} | cat; echo after-pipe $?
x=$(echo ${a b}); echo after-assign $?
