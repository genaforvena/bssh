#!/bin/sh
# A word after `sh` belongs to the child sh, never to bssh: `sh -L "echo hi"`
# is sh's own "Illegal option -L", and `sh -x WORD` / `sh -e WORD` read WORD as
# the script file sh cannot open -- exactly what dash says. bssh must hand the
# words through untouched and keep the child's status.
#
#   sh sh-options-are-the-childs.sh
#   bssh net sh-options-are-the-childs.sh
#
# Found in the owner's usage log (stumbles 6cfe4e4c, 4b20abc9, 5a29f24b).
sh -L "echo hi" 2>&1
sh -x "echo hi" 2>&1
sh -e "false; echo after" 2>&1
sh -c 'echo minus-c works'
