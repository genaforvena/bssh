#!/bin/sh
# `alias` and `unalias` word their errors as dash does: a missing name is
# `alias: NAME not found` and `unalias: NAME not found`, both status 1 and
# both WITHOUT a `FILE: LINE: ` prefix (unlike `hash: NAME: not found`).
# bssh used to quote the name (`alias: "NAME" not found`) and prefix both
# with `FILE: LINE:`. The messages go to stderr, so each is merged with 2>&1.
#
# Kept here, not in cases/: the reference shells disagree on `alias NAME`'s
# listing. dash 0.5.12 on this host prints `'ll=ls -l'` (quoted, no `alias `
# word), and the CI's alpine dash 0.5.13.5 does too, while bssh prints
# `ll='ls -l'` as bash does. The error wording matches both dashes; the
# listing is a separate bug.
#
#   sh alias-messages.sh
#   bssh net alias-messages.sh
alias ll='ls -l'
alias ll
alias nosuch 2>&1; echo st=$?
unalias nosuch 2>&1; echo st=$?
unalias ll nosuch2 2>&1; echo st=$?
echo done
