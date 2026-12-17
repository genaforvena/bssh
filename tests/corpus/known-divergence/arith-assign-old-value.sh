#!/bin/sh
# A compound assignment whose old value is not a number: dash converts the
# old value and dies with `Illegal number`, bssh reads some values it cannot
# read as numbers: a name is looked up as a variable, a too-large number
# wraps. Found by breaker 2026-12-17 (dash 0.5.12, bssh at HEAD 9ef92d1,
# completed 2026-12-17 at HEAD ea23af1).
#
#   i=abc; echo $(( i += 1 ))                dash: Illegal number: abc  (2)
#                                           bssh: 1, and i is now 1     (0)
#   i=abc; abc=5; echo $(( i += 1 ))          dash: Illegal number: abc  (2)
#                                           bssh: 6                     (0)
#   i=abc; echo $(( i -= 1 ))                dash: Illegal number: abc  (2)
#                                           bssh: -1                    (0)
#   i=abc; echo $(( i *= 2 ))                dash: Illegal number: abc  (2)
#                                           bssh: 0, and i is now 0     (0)
#   i="1+2"; echo $(( i += 1 ))              dash: Illegal number: 1+2  (2)
#                                           bssh: 4                     (0)
#   i=9223372036854775808; echo $(( i += 1 ))
#                                           dash: Illegal number: ...   (2)
#                                           bssh: -9223372036854775807  (0)
#   i=0x8000000000000000; echo $(( i += 1 ))
#                                           dash: Illegal number: ...   (2)
#                                           bssh: -9223372036854775807  (0)
#
# This is not only wording: dash keeps i as it was and bssh overwrites a
# value it could not read (or a wrapped one). The same lines differ with the
# assignment on the line before, so it is not the same-line partial-expression
# gap:
#
#   i=abc
#   echo $(( i += 1 ))                      dash: Illegal number: abc, bssh 1
#
# These agree: `i=abc; echo $(( ++i ))` is Illegal number in both, a bare
# `$(( i ))` and `$(( i + 1 ))` are too, `i=" 3 "; echo $(( i += 1 ))` is 4 in
# both, and a plain `i = 5` is 5 in both (dash does not convert the old value
# of a plain assignment).
#
# Post-increment is a separate wording gap, not this one:
# `i=abc; echo $(( i++ ))` is dash's Illegal number and bssh's
# `expecting primary: " i++ "`, while `++i` says Illegal number in both.
#
# Cause: assgnArit (shellquirk/mvdan/expand/arith.go) converts oldStr with
# arithmValue for a compound operator, and arithmValue reads a string that
# is a valid name as a *variable name*: `abc` is looked up, is unset, and
# becomes 0. A number too large comes back from dashArithmNum as a wrapped
# value rather than an error. dash converts the old value itself as one
# number and rejects it.
#
# Each line exits 2 under dash, so each runs in its own subshell; the first
# difference under bssh is the first line.
#
#   dash arith-assign-old-value.sh
#   bssh net arith-assign-old-value.sh
i=abc; ( echo $(( i += 1 )) )
i=abc; abc=5; ( echo $(( i += 1 )) )
i=abc; ( echo $(( i -= 1 )) )
i=abc; ( echo $(( i *= 2 )) )
i="1+2"; ( echo $(( i += 1 )) )
i=9223372036854775808; ( echo $(( i += 1 )) )
i=0x8000000000000000; ( echo $(( i += 1 )) )
