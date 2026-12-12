#!/bin/sh
# Invalid option to a builtin: the wording differs, the status and fatality
# agree. dash (the reference sh) says `Illegal option -9`; bssh says
# `invalid option "-9"`. umask, read, unset, wait, jobs and command all
# differ this way. (type was here too until it followed dash and stopped
# reading options; see TestType.)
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
