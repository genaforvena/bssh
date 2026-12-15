#!/bin/sh
# `alias` and `unalias` word their errors as dash does: `alias NAME` lists as
# `NAME='value'` (no `alias ` word), a missing name is `alias: NAME not found`
# and `unalias: NAME not found`, both status 1 and both WITHOUT a
# `FILE: LINE: ` prefix (unlike `hash: NAME: not found`, which has one).
# bssh used to print `alias NAME='value'`, quote the name in the not-found
# message (`alias: "NAME" not found`) and prefix both with `FILE: LINE:`.
# The messages go to stderr, so each is merged with 2>&1 to compare them.
#
#   sh 189-alias-messages.sh
#   bssh net 189-alias-messages.sh
alias ll='ls -l'
alias ll
alias nosuch 2>&1; echo st=$?
unalias nosuch 2>&1; echo st=$?
unalias ll nosuch2 2>&1; echo st=$?
echo done
