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
# bssh (2026-12-18 at 520d39b, re-measured): `${!x}` is `Bad
#       substitution`, status 2 now; `${x@Q}`, `${x/foo}`, `${%x}` -> a
#       bash-style value or the text unchanged, status 0; `${x y}` and
#       `${x!}` -> `Bad substitution`, status 2.
#
# Measured with dash 0.5.12. Found by breaker.
for e in '${!x}' '${x@Q}' '${x/foo}' '${%x}' '${x y}' '${x!}'; do
  ( eval "echo \"$e\"" ) 2>/dev/null
  echo "st=$?"
done
