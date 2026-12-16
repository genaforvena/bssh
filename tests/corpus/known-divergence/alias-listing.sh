#!/bin/sh
# `alias`: sh (dash) only substitutes an alias typed at the top level of an
# interactive-like line -- in a script it defines and lists them but never
# expands them. bssh's listing and `unalias` status match dash's
# `NAME='value'`, `alias: NAME not found` and `unalias: NAME not found`
# (status 1, no `FILE: LINE: ` prefix; see cases/188-unalias.sh).
#
#   sh alias-listing.sh
#   bssh net alias-listing.sh
#
# Kept here, not in cases/: the two dashes disagree on a bare `alias`
# listing. bssh and the host's dash 0.5.12 print `ll='ls -l'`; alpine's
# 0.5.13.5, row 2.1's reference in CI, prints `'ll=ls -l'` (quoted whole, no
# `NAME=` split). It was cases/202-alias-listing for part of 2026-12-16 and
# made CI red on 33a869a; measured 2026-12-16 on both dashes and bssh. The
# `unalias` status matches both dashes.
#
# `alias ll="ls -l"` then `ll` is a command in every shell here, so only the
# listing and the unalias status are printed deterministically.
alias ll="ls -l"
alias
unalias ll
unalias nosuch
echo "st=$?"
