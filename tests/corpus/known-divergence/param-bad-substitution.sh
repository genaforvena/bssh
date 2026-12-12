#!/bin/sh
# Parameter expansions dash rejects with `Bad substitution` (exit 2, no
# stdout) and bssh accepts with a bash-style message or bash-style value.
# Design rule 5 says bssh follows sh, so each is a divergence until bssh
# rejects it or the reference is chosen. `${x:2}` substring is not here: it
# is param-substring.sh. Each one runs in a subshell so the first fatal error
# does not hide the rest.
#
#   sh param-bad-substitution.sh
#   bssh net param-bad-substitution.sh
#
# bssh: `${!x}` -> `x: invalid indirect expansion`, status 1;
#       `${x@Q}` and `${x/foo}` -> an empty line, status 0;
#       `${%x}` -> "`${%foo}` is a mksh feature; tried parsing as bash", 2
# sh:   all four -> `Bad substitution`, status 2
#
# Measured 2026-12-12 on 9453af9 with dash 0.5.12. Found by breaker.
for e in '${!x}' '${x@Q}' '${x/foo}' '${%x}'; do
  ( eval "echo \"$e\"" ) 2>/dev/null
  echo "st=$?"
done
