#!/bin/sh
# UID, EUID and GID: bssh sets them (read-only, from the real ids, like
# bash); dash has no such variables, so a portable script sees them unset
# and may assign them.
#
#   echo "${UID-unset} ${EUID-unset} ${GID-unset}"
#   dash: unset unset unset
#   bssh: 1000 1000 1000       (the values of the user bssh runs as)
#
#   UID=5; echo "$UID"
#   dash: 5 (status 0)
#   bssh: NAME: 16: UID: is read only (status 2, script ends)
#
# Measured 2026-12-16 with dash 0.5.12 and bssh f5f59b0 on alpha.net.
echo "${UID-unset} ${EUID-unset} ${GID-unset}"
UID=5
echo "after $UID"
