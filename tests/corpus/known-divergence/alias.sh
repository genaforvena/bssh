#!/bin/sh
# `alias`: sh (dash) only substitutes an alias typed at the top level of an
# interactive-like line -- in a script it defines and lists them but never
# expands them, and `unalias NAME` for a missing name says `unalias: NAME not
# found`, status 1. bssh expands aliases in scripts (and inside functions),
# prints `alias NAME='value'` where dash prints `NAME='value'`, and `unalias`
# of a missing name is silent, status 0.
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
