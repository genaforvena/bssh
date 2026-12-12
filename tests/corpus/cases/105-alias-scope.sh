#!/bin/sh
# Alias scope: sh substitutes aliases while parsing, so an alias defined by a
# command only expands in text parsed after it: not the rest of the same line,
# not the rest of the same compound command, and not a function body already
# parsed at its definition. Each failing line runs as an unknown command, so
# the output shows which lines were expanded; the errors themselves go to
# stderr and differ between shells.
#
#   sh 105-alias-scope.sh
#   bssh net 105-alias-scope.sh
alias ll='echo HI'
ll

# Two statements on one line are one parse unit.
alias x='echo X'; x

# A compound command is parsed whole before it runs.
if true; then
	alias y='echo Y'
	y
fi
y

# A function body is parsed at its definition.
g() { u; }
alias u='echo U'
g
alias v='echo V'
h() { v; }
h

# An eval string is one parse unit.
eval 'alias r="echo R"; r'
r
