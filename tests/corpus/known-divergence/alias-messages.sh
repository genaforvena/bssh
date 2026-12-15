#!/bin/sh
# `alias` and `unalias` word their errors as dash does: a missing name is
# `alias: NAME not found` and `unalias: NAME not found`, both status 1 and
# both WITHOUT a `FILE: LINE: ` prefix (unlike `hash: NAME: not found`).
# bssh used to quote the name (`alias: "NAME" not found`) and prefix both
# with `FILE: LINE:`. The messages go to stderr, so each is merged with 2>&1.
#
# Kept here, not in cases/: `alias ll` with no name lists `ll='ls -l'` in bssh
# and in the host's dash 0.5.12, but the CI's alpine dash 0.5.13.5 prints
# `'ll=ls -l'` (quoted whole, no `alias ` word), so the listing cannot match
# both dashes. The error wording matches both dashes.
#
#   sh alias-messages.sh
#   bssh net alias-messages.sh
alias ll='ls -l'
alias ll
alias nosuch 2>&1; echo st=$?
unalias nosuch 2>&1; echo st=$?
unalias ll nosuch2 2>&1; echo st=$?
echo done
