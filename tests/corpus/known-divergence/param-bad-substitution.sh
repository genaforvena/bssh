#!/bin/sh
# Parameter expansions dash rejects with `Bad substitution` (exit 2) and
# bssh rejects with another message, or accepts with a bash-style message or
# value. Design rule 5 says bssh follows sh, so each is a divergence until
# bssh matches dash or the reference is chosen. `${x:2}` substring is not
# here: it is param-substring.sh. Each one runs in a subshell so the first
# fatal error does not hide the rest.
#
#   sh param-bad-substitution.sh
#   bssh net param-bad-substitution.sh
#
# sh:  all six -> `Bad substitution`, status 2
# bssh (2026-12-18 at be9e36e, re-measured, x unset): `${!x}`, `${x y}` and
#       `${x!}` -> `Bad substitution`, status 2; `${x@Q}` and `${x/foo}` ->
#       nothing, status 0; `${%x}` -> the parser's `` `${%foo}` is a mksh
#       feature; tried parsing as bash ``, status 2 (it is a parse error, not
#       an expansion, so it names the line and column).
#
# Measured with dash 0.5.12. Found by breaker.
for e in '${!x}' '${x@Q}' '${x/foo}' '${%x}' '${x y}' '${x!}'; do
  ( eval "echo \"$e\"" ) 2>/dev/null
  echo "st=$?"
done
