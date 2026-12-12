#!/bin/sh
# The exit status after an EXIT trap whose body returns: `trap "return 5"
# EXIT` then a normal end. sh (dash) and busybox ash keep the script's own
# status (0); bssh takes the 5 as the shell's status. bash --posix refuses
# the return (`can only return from a function or sourced script`) and exits
# 2. A `return` in an EXIT trap is a corner, but the status is observable.
#
#   sh exit-trap-return.sh
#   bssh net exit-trap-return.sh
#
# Measured 2026-12-12 on 4e53cc9. cases/97-trap-exit.sh covers the ordinary
# exit traps.
trap "return 5" EXIT
echo body
