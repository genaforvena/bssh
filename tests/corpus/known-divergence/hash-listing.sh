#!/bin/sh
# `hash` with no arguments: dash prints the remembered command paths (one
# per line) once a command has been looked up or run; bssh prints nothing
# (it remembers nothing across lookups). `hash CMD` is 0 in both, and
# `hash nosuch` is `hash: nosuch: not found`, status 1, in both.
#
#   sh hash-listing.sh
#   bssh net hash-listing.sh
#
# bssh: st=0 / (nothing) / --- / (nothing) / --- / st=1
# sh:   st=0 / /usr/bin/ls / --- / /usr/bin/ls / --- / st=1
#
# Measured 2026-12-12 on 9453af9 with dash 0.5.12. Found by breaker.
hash ls; echo st=$?
hash
echo ---
ls >/dev/null
hash
echo ---
hash nosuch; echo st=$?
