#!/bin/sh
# `local -` (dash saves and restores the option set around a function) and
# `export -p` listing format.
#
#   1. `f() { local -; set -f; }; f`: dash accepts `local -` and restores the
#      options after f, so `set -f` inside does not leak; bssh at HEAD 52ed175
#      rejects it with `local: -: bad variable name`, exit 2.
#
#   2. `export -p`: dash lists `export x='1'`; bssh lists bash's
#      `declare -x x=1`. bssh's whole environment listing differs the same
#      way, and `readonly -p` is `declare -r UID=...` lines in bssh where
#      dash prints nothing (UID, EUID, GID are not readonly variables there).
#      Only the one variable is compared, so the output is deterministic.
#
#   sh local-dash-export-p.sh
#   bssh net local-dash-export-p.sh
f() { local -; set -f; }
f
echo "after local- rc=$?"
x=1
export x
export -p | grep ' x='
