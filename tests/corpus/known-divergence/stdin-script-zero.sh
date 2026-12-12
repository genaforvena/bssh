#!/bin/sh
# $0 of a script read from stdin: sh (dash) names itself, `dash`; bssh is
# `bssh` -- right for bssh, but a script that reports its own name (usage
# messages, re-exec via "$0") prints a different word under each. Run the
# same file as an argument and both print the file name, so this is only
# about the stdin case.
#
#   sh < stdin-script-zero.sh
#   bssh net < stdin-script-zero.sh
#
# sh:   0=dash
# bssh: 0=bssh
echo "0=$0"
