#!/bin/sh
# A `!` after `||` or `&&` is the start of the next statement, not an error:
# `echo a || ! cat` prints a, and `echo a && ! true` prints a and exits 1
# (the `!` inverts true). A `!` as the right side of `|` is a parse error in
# dash and bssh alike, with the same wording; it aborts a script, so it is
# measured as a command line rather than run here:
#
#   echo a | ! cat     dash: Syntax error: "!" unexpected (2)
#                      bssh: Syntax error: "!" unexpected (2)
#
# Also from breaker's bang-after-pipe entry, measured 2026-12-14 (dash
# 0.5.12): the newline form `echo a |\n! cat` and the subshell form
# `( echo a | ! cat )` say the same "!" in both shells, with dash naming
# its line and bssh its line and column.
echo a || ! cat
echo "or=$?"
echo a && ! true
echo "and=$?"
