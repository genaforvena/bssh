#!/bin/sh
# `export -f NAME`: a bash extension that exports a shell function to child
# shells. sh (dash 0.5.12) rejects it (`export: Illegal option -f`, status 2,
# the script stops), as does busybox ash, and bssh does too now: it used to
# accept it and print the function definition, status 0 (bash --posix still
# accepts it silently, so this stays out of the sanity run). Bare `export -f`
# is the same error.
#
#   sh export-f-functions.sh
#   bssh net export-f-functions.sh
#
# Measured 2026-12-14 at cb08ee5 with dash 0.5.12. Related:
# export-p-format.sh (the listing format) and builtin-p-options.sh.
f() { echo fn; }
export -f f
echo "st=$?"
