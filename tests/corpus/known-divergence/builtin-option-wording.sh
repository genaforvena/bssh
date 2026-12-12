#!/bin/sh
# Invalid option to a builtin: bssh now says dash's `Illegal option -9` with
# status 2, not fatal, so it matches dash (the reference sh) and busybox ash
# for umask, read, unset, wait, jobs and command. bash --posix, run.sh's
# default reference, still says `invalid option` with a usage line, so this
# stays out of cases/. (type was here too until it followed dash and stopped
# reading options; see TestType.)
#
#   sh builtin-option-wording.sh
#   bssh net builtin-option-wording.sh
#
# Found by breaker 2026-12-11 on bdeaf49; bssh matched dash by 2026-12-12 at
# 48113b9 (d482f0e and 36b600f: TestUnsetOptionsMatchDash,
# TestReadOptionsMatchDash, TestPwdCdUmaskOptionsMatchDash).
umask -9
read -9 </dev/null
unset -9
wait -9
jobs -9
command -9
