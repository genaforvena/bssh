#!/bin/sh
# `local -` saves the shell options on entry and restores them at return in
# dash and bash; bssh rejects it as a variable name.
#
#   sh local-dash.sh
#   bssh net local-dash.sh
#
# Measured 2026-12-12 on bf0948d with dash 0.5.12 and bash --posix:
#   dash: in f: errexit off / after f: errexit on (restored)
#   bash --posix: same
#   bssh: `local: -: bad variable name`, status 2, the function body never runs
# busybox ash 1.36 accepts `local -` but does not restore errexit, so it is
# the odd one here, not bssh alone.
set -e
f() { local -; set +e; false; echo "in f: errexit off"; }
f
echo "after f: errexit on"
false && echo "errexit not restored"
echo end
