#!/bin/sh
# Alias scope: sh substitutes aliases while parsing, so an alias defined by a
# command only expands for commands parsed after it, not for the rest of the
# same line or the same compound command. bssh expands at run time, so it
# printed X and Y where sh (and bash --posix) say "x: not found" and run the
# later y only.
#
#   sh alias-scope.sh
#   bssh net alias-scope.sh
#
# Found by breaker 2026-12-12 on 7543b0e.
alias ll='echo HI'
ll
alias x='echo X'; x
if true; then
	alias y='echo Y'
	y
fi
y
alias z='echo Z'
if true; then
	z
fi
