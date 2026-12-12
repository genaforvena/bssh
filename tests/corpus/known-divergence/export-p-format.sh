#!/bin/sh
# `export -p` and `readonly -p`: bssh lists them in bash's `declare -x NAME=value`
# form, dash in `export NAME='value'` / `readonly NAME='value'` form (a value
# in single quotes, an empty value as `NAME=''`, a name with no value bare,
# and a single quote as `'"'"'`). The set of names also differs: dash lists
# only the exported (or read-only) ones, while bssh also lists the read-only
# UID/GID/EUID for readonly -p, and quotes a value with a single quote in
# double quotes (`Q="it's"`).
#
#   sh export-p-format.sh
#   bssh net export-p-format.sh
#
# Measured 2026-12-12 on bd11da5 with dash 0.5.12:
#   dash: export A='1' ... Q='it'"'"'s' ... export UNSET_VAR_XYZ
#   bssh: declare -x A=1 ... declare -x Q="it's" ... declare -x UNSET_VAR_XYZ
# Found by breaker 2026-12-12 from the owner's `export -p` usage.
export A=1
export Q="it's"
export EMPTY=
export UNSET_VAR_XYZ
export -p
echo ---
readonly R=2
readonly -p
