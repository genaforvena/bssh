#!/bin/sh
# Invalid option to a builtin: the wording differs, the status and fatality
# agree. dash (the reference sh) says `Illegal option -9`; bssh says
# `invalid option "-9"`. umask, read, unset, wait, jobs and command all
# differ this way. type is a separate difference: dash has no options there
# and treats -9 as a name to look up (`-9: not found`, status 127), while
# bssh rejects it as an option (status 2).
#
#   sh builtin-option-wording.sh
#   bssh net builtin-option-wording.sh
#
# Found by breaker 2026-12-11 on bdeaf49.
umask -9
read -9 </dev/null
unset -9
wait -9
jobs -9
command -9
type -9 x
