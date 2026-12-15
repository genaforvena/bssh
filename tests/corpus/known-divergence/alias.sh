#!/bin/sh
# `alias`: sh (dash) only substitutes an alias typed at the top level of an
# interactive-like line -- in a script it defines and lists them but never
# expands them. The listing and the messages are dash's now: `NAME='value'`,
# `alias: NAME not found` and `unalias: NAME not found`, status 1, with no
# `FILE: LINE: ` prefix (fixed 2026-12-15, cases/189-alias-messages.sh;
# `unalias` of a missing name was silent with status 0 before that,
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
