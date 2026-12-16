#!/bin/sh
# `alias`: sh (dash) only substitutes an alias typed at the top level of an
# interactive-like line -- in a script it defines and lists them but never
# expands them. The listing and the messages are dash's: `NAME='value'`,
# `alias: NAME not found` and `unalias: NAME not found`, status 1, with no
# `FILE: LINE: ` prefix (see cases/188-unalias.sh; `unalias` of a missing name
# was silent with status 0 before 2026-12-15).
#
#   sh 202-alias-listing.sh
#   bssh net 202-alias-listing.sh
#
# Moved from known-divergence when bssh matched dash (2026-12-16). `alias
# ll="ls -l"` then `ll` is a command in every shell here, so only the listing
# and the unalias status are printed deterministically.
alias ll="ls -l"
alias
unalias ll
unalias nosuch
echo "st=$?"
