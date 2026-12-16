#!/bin/sh
# `${x:off}` (substring) and `${x/pat/rep}` (replace) are bash extensions:
# dash rejects both with `Bad substitution` (exit 2, script ends), bssh
# expands them. Design rule 5 says bssh follows sh, so this is a divergence
# until bssh rejects them or the reference is chosen. `${x:2}` alone is in
# param-substring.sh and `${x/foo}` with no replacement in
# param-bad-substitution.sh; this script has a replacement and an offset
# with a length. Each one runs in a subshell so the first fatal error does
# not hide the rest.
#
#   sh param-bash-substring-replace.sh
#
# dash: NAME: LINE: Bad substitution (in each subshell), so only st=2 lines.
# bssh: yz / abz / yz / st=0 each.
#
# Measured 2026-12-16 at HEAD f5f59b0 with dash 0.5.12 on alpha.net,
# against bash --posix 5.2 (which prints the same as bssh). Found by breaker.
v=xyz
( echo "${v:1}" ) 2>/dev/null
echo "st=$?"
( echo "${v/xy/ab}" ) 2>/dev/null
echo "st=$?"
( echo "${v:1:1}" ) 2>/dev/null
echo "st=$?"
