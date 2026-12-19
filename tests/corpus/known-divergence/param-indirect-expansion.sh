#!/bin/sh
# `${!name}` is bash's indirect expansion: dash has no `!` operator there
# and rejects the whole expansion as `Bad substitution` (exit 2). bssh
# expands it as bash does. Found by breaker 2026-12-18 (dash 0.5.12,
# one-machine network, HEAD da5b0e9). `${!x}` with x unset already says
# Bad substitution in both; what remains is a `!` bssh can act on.
#
#   a=x; echo ${!a}     dash: Bad substitution (2)
#                       bssh: prints the value of $x, empty here (0)
#   b=y; a=b; echo ${!a} dash: Bad substitution (2)
#                       bssh: prints y (0)
#   set -- p q; echo ${!1}   dash: Bad substitution (2)
#                            bssh: prints nothing (0), not $1
#   echo ${!@}          dash: Bad substitution (2)
#                       bssh: prints nothing (0)
#
# Each line runs in a subshell: the error is fatal to the shell.
( a=x; echo ${!a} )
( b=y; a=b; echo ${!a} )
( set -- p q; echo ${!1} )
( echo ${!@} )
