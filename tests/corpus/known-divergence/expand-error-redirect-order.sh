#!/bin/sh
# A fatal expansion error on a command with a redirection: dash writes the
# message to the shell's original stderr, bssh writes it through the
# statement's redirections. Found by breaker 2026-12-18 at HEAD 328acb5
# (dash 0.5.12, one-machine network). Exit status 2 agrees.
#
#   echo $(( 1/0 )) 2>/dev/null
#     dash: arithmetic expression: division by zero: " 1/0 " on stderr
#     bssh: nothing
#   echo $(( 1/0 )) 2>err.txt
#     dash: the message on stderr, err.txt empty
#     bssh: stderr empty, err.txt holds the message
#
# The same for ${x?} and for a declaration (export/readonly/local) with an
# expansion error, with any stderr redirection (2>/dev/null, 2>&1, 2>FILE).
# A plain assignment (x=$(( 1/0 )) 2>/dev/null) agrees: both write nothing.
# This is the other side of set-u-redirect.sh, where bssh honors 2>&1 and
# dash does not: bssh opens the statement's redirections before it expands
# the command's words (stmtSync, shellquirk/mvdan/interp/runner.go), and dash
# reports the error before it redirects. Not f7681d5's regression: the
# pre-fix binary does the same (status 1 then, 2 now).
#
#   dash expand-error-redirect-order.sh
#   bssh net expand-error-redirect-order.sh
echo $(( 1/0 )) 2>/dev/null
echo ${x?} 2>/dev/null
