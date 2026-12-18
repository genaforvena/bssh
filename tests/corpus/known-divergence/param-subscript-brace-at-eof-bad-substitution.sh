#!/bin/sh
# A `$(` opened inside a subscript is not closed before the expansion's `}`:
# dash scans the subscript as ordinary text and words the stray `}` as what
# it wanted (a `)`), while bssh parses the subscript as bash's arithmetic
# index and rejects the whole expansion as `Bad substitution`.
# Found by breaker 2026-12-18 at HEAD 86784af (dash 0.5.12, one-machine
# network).
#
#   echo ${a[$(}   dash: Syntax error: "}" unexpected (expecting ")") (2)
#                   bssh: Bad substitution (2)
#
# Same family as param-subscript-bad-substitution.sh: dash has no subscript.
#
#   dash param-subscript-brace-at-eof-bad-substitution.sh
#   bssh net param-subscript-brace-at-eof-bad-substitution.sh
( echo ${a[$(} )
