#!/bin/sh
# `alias`: sh (dash) only substitutes an alias typed at the top level of an
# interactive-like line -- in a script it defines and lists them but never
# expands them. bssh expands aliases in scripts (and inside functions), and
# prints `alias NAME='value'` where dash prints `NAME='value'`; `alias NAME`
# for a missing name is `alias: NAME not found`, status 1, as dash (with
# bssh's `FILE: LINE:` prefix). `unalias` of a missing name was silent, status
# 0, and is now dash's `unalias: NAME not found`, status 1 (fixed 2026-12-15,
# cases/188-unalias.sh).
#
#   sh alias.sh
#   bssh net alias.sh
#
# Measured 2026-12-12 on 4e53cc9 with dash 0.5.12 (the corpus reference) and
# bash --posix. `alias ll="ls -l"` then `ll` is a command in every shell here,
# so only the listing and the unalias status are printed deterministically.
alias ll="ls -l"
alias
unalias ll
unalias nosuch
echo "st=$?"
