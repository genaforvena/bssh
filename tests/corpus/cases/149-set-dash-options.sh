#!/bin/sh
# Every set option dash accepts is accepted, and the ones it rejects are
# still "Illegal option". Each is in a subshell (2>/dev/null) so a shell
# that rejects one still runs the rest, and the status of the subshell is
# compared: -b, -p, -v, and the -o names dash knows; -m and -o monitor
# warn without a tty and succeed; -Z is illegal. The reference is dash.
# bash --posix, run.sh's default second shell when dash is the first, is a
# bash and differs on -o stdin/debug/interactive and on -h/-t (it knows
# hashall and onecmd); those are bash's own extensions, not sh, so they are
# left out and this case checks sh behaviour only.
for opt in -b -p -v +v -o:notify -o:privileged -o:nolog -o:emacs -o:vi \
	-o:ignoreeof -o:monitor; do
	name=${opt#*:}
	case $opt in
	-o:*) ( set -o "$name" ) 2>/dev/null ;;
	*) ( set "$opt" ) 2>/dev/null ;;
	esac
	echo "$opt=$?"
done
( set -m ) 2>/dev/null
echo "m=$?"
( set -Z ) 2>/dev/null
echo "Z=$?"
echo end
