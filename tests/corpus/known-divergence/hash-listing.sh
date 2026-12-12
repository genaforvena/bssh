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
# After a lookup dash also calls the command a tracked alias, measured
# 2026-12-12 at HEAD 585ca9c: `command -V ls` is `ls is /usr/bin/ls` in
# both before it, then dash: `ls is a tracked alias for /usr/bin/ls`,
# bssh: `ls is /usr/bin/ls`.
command -V ls
hash ls
command -V ls
# Measured 2026-12-12 on 9453af9 with dash 0.5.12. Found by breaker.
hash ls; echo st=$?
hash
echo ---
ls >/dev/null
hash
echo ---
hash nosuch; echo st=$?
