#!/bin/sh
# A subscript on a name is not a parameter expansion in dash: it scans ${...}
# to its closing brace and rejects the whole expansion as `Bad substitution`.
# bssh parses the subscript as bash's arithmetic index and evaluates it.
# Found by breaker 2026-12-18 at HEAD a93723e (dash 0.5.12, one-machine
# network). Exit status differs too: 2 in dash, 0 or 2 in bssh.
#
#   echo ${a[1+1]}   dash: Bad substitution (2), nothing printed
#                    bssh: prints an empty line (0)
#   echo ${a[b]}     dash: Bad substitution (2)
#                    bssh: prints an empty line (0)
#
# A subscript that does not parse now matches dash (`Bad substitution`,
# parser.go subscriptErr): `echo ${a[1}` and `echo ${a[1+]}` are both
# `1: Bad substitution` in each shell. What remains is a subscript that
# parses: bssh evaluates it as bash's index, dash has no subscript at all.
#
# cases/arith-subscript-wording.sh records that ${x[1]} "stays a separate
# divergence (dash: Bad substitution; bssh: evaluates it)": this is its
# script.
#
#   dash param-subscript-bad-substitution.sh
#   bssh net param-subscript-bad-substitution.sh
( echo ${a[1+1]} )
( echo ${a[b]} )
