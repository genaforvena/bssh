#!/bin/sh
# -p on builtins dash does not take it for: bssh now says dash's
# `Illegal option -p` with status 2, not fatal, for both `umask -p` and
# `pwd -p`, and matches busybox ash too (lowercase wording there).
# bash --posix, run.sh's default reference, still takes `umask -p` and
# rejects `pwd -p` with its own usage line, so this stays out of cases/.
#
#   sh builtin-p-options.sh
#   bssh net builtin-p-options.sh
#
# Measured 2026-12-12 on 1285eee with dash 0.5.12. Found by breaker;
# matched dash and ash by 2026-12-12 at 48113b9 (d482f0e,
# TestPwdCdUmaskOptionsMatchDash).
umask -p; echo st=$?
pwd -p; echo st=$?
