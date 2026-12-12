#!/bin/sh
# `builtin CMD`: dash has no `builtin` word, so it is a plain command name and
# fails as `builtin: not found` (127); bssh runs CMD as a shell builtin
# (`builtin echo hi` prints hi).
#
#   sh builtin-word.sh
#   bssh net builtin-word.sh
#
# bssh: hi / st=0
# sh:   builtin: not found / st=127
#
# Measured 2026-12-12 on 21b8598 with dash 0.5.12. Found by breaker.
builtin echo hi
echo st=$?
