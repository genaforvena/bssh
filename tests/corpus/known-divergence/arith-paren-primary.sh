#!/bin/sh
# A token that starts no primary, inside parentheses: dash's grammar has
# not read a value yet, so it still wants a primary, not the `)`.
#
#   $(( ( @ 1 ) ))  dash: arithmetic expression: expecting primary: " ( @ 1 ) "
#                   bssh: arithmetic expression: expecting ')': " ( @ 1 ) "
#
# `( @ )`, `(@@)`, `( : )`, `( : 1)`, `(: 1)` now match dash (fixed
# 2026-12-13, TestArithmParseErrorMatchesDash and TestArithmErrorSaysWhere).
# Still diverging: `( @ 1 )` and `(@ 1)`. bssh's LitWord wording cannot
# tell junk before a value from junk after one without lexing the
# expression. The `expecting ')'` wording is right once a value has been
# read (`(08)`, `( 0x )`, `(x@)`, `(1 @ 2)`). All exit 2, so only the first runs.
#
# Measured 2026-12-13 with dash 0.5.12.
echo $(( ( @ ) )); echo "at rc=$?"
echo $(( ( : ) )); echo "colon rc=$?"
echo $(( ( @ 1 ) )); echo "at-one rc=$?"
echo $(( (@ 1) )); echo "tight rc=$?"
