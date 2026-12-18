#!/bin/sh
# Row 2.1 corpus: every case runs once under sh and once under another shell,
# then stdout and exit status are compared byte for byte.
#
#   tests/corpus/run.sh                        # sh vs bash --posix (corpus sanity)
#   tests/corpus/run.sh --bssh 'bssh home'    # sh vs bssh on a one-machine network
#   tests/corpus/run.sh --only 04-glob
#
# Cases are written against dash, the sh the tests are measured on, so on a
# busybox sh the sanity run may fail: alpine's sh rejects `exit +3`, which dash
# accepts. The --bssh run inside the alpine container compares against bssh,
# not against that sh.
#
# The --bssh command must behave like a shell that accepts a script path as its
# next argument: `bssh home FILE` runs FILE. A case is cases/NAME.sh.
# The run swaps HOME, so a bssh command that reads its network file from the
# user config directory must name it: BSSH_CONFIG_DIR=$HOME/.config/bssh.
# XDG_STATE_HOME is under the same temp HOME, so a bssh run here never appends
# to the owner's real usage log (AGENTS.md, "Testing like a real user").
# cases/NAME.stdin feeds its stdin; cases/NAME.setup pre-creates files.
# cases/NAME.no-sanity skips the case in the sanity run only, when bash
# --posix disagrees with dash on purpose (the case header says why).
# Cases must be deterministic and must not print absolute paths, hostnames,
# dates or $$: the two runs use different directories.
set -u
root=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
cases=$root/cases
# The first side is dash when it is installed (the reference shell the cases
# are measured on); elsewhere it is plain sh.
ref='sh'
command -v dash >/dev/null 2>&1 && ref='dash'
other='bash --posix'
# The second side is bash --posix unless --bssh replaces it; a case with
# cases/NAME.no-sanity is skipped in the sanity run only, where a reference
# shell disagrees with dash on purpose (see its header).
sanity=1
only=
keep=0
while [ $# -gt 0 ]; do
	case $1 in
	--bssh)
		[ $# -ge 2 ] || { echo "run.sh: --bssh needs a command" >&2; exit 2; }
		other=$2
		sanity=0
		shift 2
		;;
	--sh-only)
		other='bash --posix'
		sanity=1
		shift
		;;
	--only)
		[ $# -ge 2 ] || { echo "run.sh: --only needs a case name" >&2; exit 2; }
		only=$2
		shift 2
		;;
	--keep)
		keep=1
		shift
		;;
	-h | --help)
		sed -n '2,13p' "$0" | sed 's/^# \{0,1\}//'
		exit 0
		;;
	*)
		echo "run.sh: unknown argument: $1" >&2
		exit 2
		;;
	esac
done

tmp=$(mktemp -d "${TMPDIR:-/tmp}/bssh-corpus.XXXXXX") || exit 3
if [ "$keep" = 0 ]; then
	trap 'rm -rf "$tmp"' EXIT HUP INT TERM
else
	echo "keeping $tmp"
fi

pass=0
fail=0
for script in "$cases"/*.sh; do
	[ -e "$script" ] || { echo "run.sh: no cases in $cases" >&2; exit 3; }
	name=${script##*/}
	name=${name%.sh}
	[ -z "$only" ] || [ "$name" = "$only" ] || continue
	# A case may opt out of the sanity run: cases/NAME.no-sanity, when the
	# bash --posix reference disagrees with dash on purpose. It still runs
	# against bssh with --bssh.
	if [ "$sanity" = 1 ] && [ -f "$cases/$name.no-sanity" ]; then
		continue
	fi
	work=$tmp/$name
	mkdir -p "$work/home" "$work/tmp" "$work/sh" "$work/other"
	if [ -f "$cases/$name.setup" ]; then
		for side in sh other; do
			( cd "$work/$side" && HOME=$work/home TMPDIR=$work/tmp sh "$cases/$name.setup" ) ||
				{ echo "FAIL $name (setup)"; fail=$((fail + 1)); continue 2; }
		done
	fi
	stdin=/dev/null
	[ -f "$cases/$name.stdin" ] && stdin=$cases/$name.stdin

	( cd "$work/sh" && HOME=$work/home TMPDIR=$work/tmp XDG_STATE_HOME=$work/home/.local/state LC_ALL=C $ref "$script" ) <"$stdin" >"$work/sh.out" 2>"$work/sh.err"
	sh_status=$?
	( cd "$work/other" && HOME=$work/home TMPDIR=$work/tmp XDG_STATE_HOME=$work/home/.local/state LC_ALL=C sh -c "$other \"\$@\"" sh "$script" ) <"$stdin" >"$work/other.out" 2>"$work/other.err"
	other_status=$?

	if [ "$sh_status" = "$other_status" ] && cmp -s "$work/sh.out" "$work/other.out"; then
		echo "PASS $name (exit $sh_status)"
		pass=$((pass + 1))
	else
		echo "FAIL $name: sh exit $sh_status, other exit $other_status"
		diff -u "$work/sh.out" "$work/other.out" || :
		echo "--- stderr (sh) ---"
		cat "$work/sh.err"
		echo "--- stderr (other) ---"
		cat "$work/other.err"
		fail=$((fail + 1))
	fi
done

echo "$pass passed, $fail failed"
[ "$fail" = 0 ]
