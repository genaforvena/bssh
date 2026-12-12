#!/bin/sh
# printf %q: a bash extension. sh (dash 0.5.12) rejects it, `printf: %q:
# invalid directive`, status 2, and prints nothing; bssh quotes the word
# (`a b`, `abc`) and carries on. Design rule 5 says bssh follows sh, so this
# stays a divergence until bssh rejects %q too.
#
#   sh printf-q.sh
#   bssh net printf-q.sh
#
# sh:   (no output, status 2)
# bssh: a\ b abc
printf '%q\n' 'a b'
printf '%q\n' abc
