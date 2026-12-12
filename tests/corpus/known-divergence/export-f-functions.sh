#!/bin/sh
# `export -f NAME`: a bash extension that exports a shell function to child
# shells. sh (dash) and busybox ash reject it (`export: Illegal option -f`,
# status 2, the script stops); bssh accepts it and prints the function
# definition, status 0. bash --posix accepts it silently. Bare `export -f`
# with no names is 0 and prints nothing in bssh and bash.
#
#   sh export-f-functions.sh
#   bssh net export-f-functions.sh
#
# Measured 2026-12-12 on 4e53cc9. Related: export-p-format.sh (the listing
# format) and builtin-p-options.sh.
f() { echo fn; }
export -f f
echo "st=$?"
