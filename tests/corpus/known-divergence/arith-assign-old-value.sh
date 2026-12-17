#!/bin/sh
# A compound assignment whose old value is not a number: dash converts the
# old value and dies with `Illegal number`, bssh reads it as 0 and assigns.
# Found by breaker 2026-12-17 (dash 0.5.12, bssh at HEAD 9ef92d1).
#
#   i=abc; echo $(( i += 1 ))     dash: Illegal number: abc   (2)
#                                 bssh: 1, and i is now 1     (0)
#   i=abc; echo $(( i -= 1 ))     dash: Illegal number: abc   (2)
#                                 bssh: -1                    (0)
#   i=abc; echo $(( i *= 2 ))     dash: Illegal number: abc   (2)
#                                 bssh: 0, and i is now 0     (0)
#   i="1+2"; echo $(( i += 1 ))   dash: Illegal number: 1+2   (2)
#                                 bssh: 4                     (0)
#
# This is not only wording: dash keeps i as it was and bssh overwrites a
# value it could not read. The same lines differ with the assignment on the
# line before, so it is not the same-line partial-expression gap.
#
# These agree: `i=abc; echo $(( ++i ))` is Illegal number in both, a bare
# `$(( i ))` and `$(( i + 1 ))` are too, and a plain `i = 5` is 5 in both
# (dash does not convert the old value of a plain assignment).
#
# Post-increment is a separate wording gap: `i=abc; echo $(( i++ ))` is dash
# Illegal number and bssh `expecting primary: " i++ "`, while with the
# assignment on the line before both say Illegal number.
#
# Cause: assgnArit (shellquirk/mvdan/expand/arith.go) converts oldStr with
# arithmValue for a compound operator, and arithmValue reads a string that
# is a valid name as a *variable name*: `abc` is looked up, is unset, and
# becomes 0. `1+2` is read as an expression, 3. dash converts the old value
# itself and rejects it.
#
# Each line exits 2 under dash, so each runs in its own subshell; the first
# difference under bssh is the first line.
#
#   dash arith-assign-old-value.sh
#   bssh net arith-assign-old-value.sh
i=abc; ( echo $(( i += 1 )) )
i=abc; ( echo $(( i -= 1 )) )
i=abc; ( echo $(( i *= 2 )) )
i="1+2"; ( echo $(( i += 1 )) )
