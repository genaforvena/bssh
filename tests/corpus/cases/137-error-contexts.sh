#!/bin/sh
# Errors in a script carry the script name and line, then the message, and
# they leave the same status as sh. Each line here is a class the owner's
# usage log showed as a failed command:
#   shift with no arguments left: "shift: can't shift that many", status 2,
#   fatal (the rest of the script does not run);
#   division by zero: 'arithmetic expression: division by zero: "1/0"',
#   status 2, fatal;
#   local outside a function: "local: not in a function", status 2, fatal.
# A fatal line ends the script, so each is the last line of its own run: the
# script re-executes itself with an argument, one case per run.
case $1 in
"")
	"$0" shift
	echo "shift: not fatal"
	"$0" arith
	echo "arith: not fatal"
	"$0" local
	echo "local: not fatal"
	exit 0
	;;
shift)
	shift 1 2 3
	shift 5
	;;
arith)
	echo $((1 / 0))
	;;
local)
	local x=1
	;;
esac
echo after
