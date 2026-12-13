#!/bin/sh
# Every set option all reference shells accept is accepted, and the ones they
# reject are still "Illegal option". Each is in a subshell (2>/dev/null) so a
# shell that rejects one still runs the rest, and the status of the subshell is
# compared: -b, -v, and the -o names every sh knows; -m and -o monitor warn
# without a tty and succeed; -Z is illegal. The reference is dash.
# Options the references disagree on are left out: bash --posix, run.sh's
# default second shell, accepts -o stdin/debug/interactive and -h/-t, and
# busybox ash, the sh in the row 2.1 container, rejects -p and the -o names
# privileged/nolog/emacs. Those are each shell's own choice; bssh follows
# dash on them, pinned in internal/session/fatal_test.go.
for opt in -b -v +v -o:notify -o:vi \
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
