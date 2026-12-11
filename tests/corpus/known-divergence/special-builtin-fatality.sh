#!/bin/sh
# Special-builtin error fatality: dash and bash --posix both exit 2 and do
# NOT continue after these errors in a non-interactive script.
# bssh prints an error, continues, and exits 0. Verified 2026-12-10,
# 3 runs each, stable. This is a bug, not a parity choice: both references
# agree and POSIX requires a special builtin error to be fatal here.
#   exit abc      dash/bash: exit 2, no output; bssh: "after", exit 0
#   set -Z        dash/bash: exit 2, no output; bssh: "after", exit 0
#   set -o badname dash/bash: exit 2, no output; bssh: "after", exit 0
echo before
exit abc
echo after
