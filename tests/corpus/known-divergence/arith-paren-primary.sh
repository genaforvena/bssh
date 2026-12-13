#!/bin/sh
# A token that starts no primary, inside parentheses: dash's grammar has
# not read a value yet, so it still wants a primary, not the `)`.
#
#   $(( ( @ ) ))  dash: arithmetic expression: expecting primary: " ( @ ) "
#                 bssh: arithmetic expression: expecting ')': " ( @ ) "
#
# Same for `:`, and for any of them with more after it (`( @ 1 )`,
# `(@ 1)`). Outside parentheses both say `expecting primary`. The
# `expecting ')'` wording bssh now uses is right only once a value has
# been read (`(08)`, `( 0x )`, `(x@)`). It was correct before the
# `expecting ')'` change for `( @ )` and `( : )`; `(@ 1)` was already
# `expecting ')'` (dash wants primary). All exit 2, so only the first runs.
#
# Measured 2026-12-13 at HEAD 5a8e98c with dash 0.5.12.
echo $(( ( @ ) )); echo "at rc=$?"
echo $(( ( : ) )); echo "colon rc=$?"
echo $(( ( @ 1 ) )); echo "at-one rc=$?"
echo $(( (@ 1) )); echo "tight rc=$?"
