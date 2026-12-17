#!/bin/sh
# A compound assignment or increment whose old value is not a number: dash
# converts the old value as one number and dies with `Illegal number`. bssh
# used to read a name as a variable to look up and wrapped a too-large
# number. Found by breaker 2026-12-17 (dash 0.5.12, bssh at HEAD 9ef92d1),
# fixed 2026-12-17 by arithmOldValue (shellquirk/mvdan/expand/arith.go).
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
# This was not only wording: dash kept i as it was while bssh overwrote a
# value it could not read (or a wrapped one). The same lines differed with
# the assignment on the line before, so it was not the same-line
# partial-expression gap:
#
#   i=abc
#   echo $(( i += 1 ))                      dash: Illegal number: abc, bssh 1
#
# These agree: a bare `$(( i ))` and `$(( i + 1 ))` are Illegal number too,
# `i=" 3 "; echo $(( i += 1 ))` is 4 in both, and a plain `i = 5` is 5 in both
# (dash does not convert the old value of a plain assignment).
#
# Post-increment is a separate wording gap, not this one:
# `i=abc; echo $(( i++ ))` is dash's Illegal number and bssh's
# `expecting primary: " i++ "`.
#
# Each line exits 2, so each runs in its own subshell and the script's own
# status stays 2:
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
