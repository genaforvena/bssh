#!/bin/sh
# More parameter expansions that are bash extensions, so dash rejects each
# with `Bad substitution` (exit 2) and bssh expands it. Design rule 5 says
# bssh follows sh, so each is a divergence until bssh rejects it or the
# reference is chosen. Neighbours: param-substring.sh (${x:2}),
# param-bash-substring-replace.sh (${x/pat/rep}), param-bad-substitution.sh
# (${x@Q}, ${x/foo}, ${%x}, ${!x}), param-subscript-bad-substitution.sh
# (${a[1+1]}). This script has the case operators, the ${#x[@]} count, a
# substring offset that is a backslash and a newline, and the @ transform.
# Each one runs in a subshell so the first fatal error does not hide the rest.
#
#   sh param-bash-only-operators.sh
#   bssh net param-bash-only-operators.sh
#
# dash: `Bad substitution` for every line, so only st=2 lines.
# bssh: bc / abc / 1 / ABC / abc, st=0 each (the last one reads ${x:\n}
# as an offset of `\n`, which it drops, so it prints the value unchanged).
#
# Measured 2026-12-18 at HEAD d90de8e with dash 0.5.12 on alpha.net,
# against bssh of that commit.
x=abc
( echo "${x:1}" ) 2>/dev/null
echo "st=$?"
( echo "${x@Q}" ) 2>/dev/null
echo "st=$?"
( echo "${#x[@]}" ) 2>/dev/null
echo "st=$?"
( echo "${x^^}" ) 2>/dev/null
echo "st=$?"
( echo "${x:\n}" ) 2>/dev/null
echo "st=$?"
