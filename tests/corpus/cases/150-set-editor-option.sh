#!/bin/sh
# `set -o vi`/`emacs` change only the editor option: they leave alias
# expansion alone. bssh used to read vi's slot for alias expansion, so
# `set +o vi` silently stopped expanding aliases (and vi showed on at start).
alias hi='echo HI'
hi
set +o vi
hi
set -o vi
hi
set -o emacs
hi
