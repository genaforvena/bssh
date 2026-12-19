#!/bin/sh
# `${x:1}` inside `$(( ))`: dash has no substring expansion, so it says `Bad
# substitution` (exit 2) even here; bssh expands it as bash does and the
# arithmetic reads the result (0 for a non-numeric value). Same family as
# param-substring.sh, which has the expansion outside arithmetic. Design
# rule 5 says bssh follows sh, so this is a divergence until bssh rejects it
# or the reference is chosen.
#
#   dash param-substring-in-arith.sh
#   bssh net param-substring-in-arith.sh
#
# Measured 2026-12-19 at HEAD b221b0b with dash 0.5.12 on a one-machine
# network:
#   x=abc; echo $(( ${x:1} ))   dash: Bad substitution (2)   bssh: 0 (0)
#   echo $(( ${x:1} ))         dash: Bad substitution (2)   bssh: 0 (0)
#   echo $(( ${x:-1} ))        both 1 (the `:-` operator is sh's)
x=abc
( echo $(( ${x:1} )) ) 2>/dev/null
echo "st=$?"
( echo $(( ${x:1} )) ) 2>/dev/null
echo "st=$?"
( echo $(( ${x:-1} )) ) 2>/dev/null
echo "st=$?"
