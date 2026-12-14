#!/bin/sh
# `!` as the right side of `|` (or after `||`): both are parse errors, and
# the wording differs.
#
# Measured 2026-12-14 at HEAD 590d6a1 (dash 0.5.12, bash 5.2.21 --posix),
# bssh built from that commit on the one-machine alpha.net network:
#
#   echo a | ! cat        dash: Syntax error: "!" unexpected      (2)
#                         bssh: `!` can only be used in full statements (2)
#   echo a |
#   ! cat                 dash: 2: Syntax error: "!" unexpected  (2)
#                         bssh: 2:1: `!` can only be used ...     (2)
#   ( echo a | ! cat )    dash: Syntax error: "!" unexpected      (2)
#                         bssh: 1:12: `!` can only be used ...    (2)
#
# A parse error aborts the whole script in both shells, even inside a
# subshell, so only one form runs here; the others are the command lines
# above. bash --posix also rejects them (`syntax error near unexpected
# token '!'`), so only the wording is bssh's own: the status (2) and the
# fact of the error agree. bssh's `echo a && ! true` runs in both. Found by
# breaker.
echo a | ! cat
echo "st=$?"
