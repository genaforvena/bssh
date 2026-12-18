#!/bin/sh
# A subscript still open when the expansion's `}` arrives, with that `}` as
# the last byte: dash has no subscript, so it takes the `}` as the
# expansion's closing brace and rejects the expansion whole with `Bad
# substitution`; bssh used to treat end of input as "no closing brace left"
# and say `Syntax error: Missing '}'`. Both exit 2, nothing on stdout.
# Found by breaker 2026-12-18 (dash 0.5.12, one-machine network); fixed
# 2026-12-18 by dropping that early return in subscriptErr, so the scan
# judges the `}` itself. The corpus compares stdout and exit status only,
# so this case passes either way: the stderr wording is pinned by
# TestBadSubstitutionWordingMatchesDash (internal/session/fatal_test.go).
#
# A truly unclosed subscript still says Missing '}' in both shells, and so
# does an expansion whose input ends inside it.
#
# Each line runs in a subshell: a syntax error is fatal, so unwrapped cases
# would hide each other.
( eval "echo \${a[1}" )
( eval "echo \${a[}" )
( eval "echo \${a[1+}" )
( eval "echo \${a[1" )
