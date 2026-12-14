#!/bin/sh
# A token that starts no primary, inside parentheses: dash's grammar has
# not read a value yet, so it still wants a primary, not the `)`.
#
# `( @ )`, `(@@)`, `( : )`, `( : 1)`, `(: 1)`, `( @ 1 )` and `(@ 1)` now
# match dash (fixed 2026-12-13, TestArithmParseErrorMatchesDash and
# TestArithmErrorSaysWhere): bssh looks at the first token after the
# innermost open `(` to tell a primary dash still wants from the `)` it
# wants after a value. Still diverging: `(1, @)` and `((1, @))`, where a
# comma was read first: dash wants the `)`, bssh the primary. All exit 2,
# so only the first runs.
#
# Measured 2026-12-13 with dash 0.5.12.
echo $(( ( @ ) )); echo "at rc=$?"
echo $(( ( : ) )); echo "colon rc=$?"
echo $(( ( @ 1 ) )); echo "at-one rc=$?"
echo $(( (@ 1) )); echo "tight rc=$?"
