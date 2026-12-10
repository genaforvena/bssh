#!/bin/sh
# Row 11.4: the plant reads the usage log, not terminal windows. checks/usage.py
# reports the last day's runs and failure rate, each error not yet handled, and
# is UNKNOWN when the log is missing or stale on a host where bssh is installed.
#
#   tests/harness/row-11.4.sh
#
# The check is exercised on fixture logs (one JSON line per run, as bssh writes
# them), with a stand-in `bssh` on PATH so "installed" is decided by the fixture:
#   - no log, bssh installed: UNKNOWN (exit 3);
#   - a log older than a day: UNKNOWN;
#   - a fresh log with a failed run: RED (2), the error named and NOT HANDLED,
#     the failure rate printed;
#   - the same error listed in the handled file: GREEN (0), its coverage shown;
#   - a different error in the same log: still RED, so handled is per class;
#   - bssh not installed and no log: UNKNOWN, not RED.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
check=$root/checks/usage.py
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT HUP INT TERM

mkdir "$tmp/bin"
printf '#!/bin/sh\nexit 0\n' > "$tmp/bin/bssh"
chmod +x "$tmp/bin/bssh"
export PATH=$tmp/bin:$PATH
export XDG_STATE_HOME=$tmp/state
log=$XDG_STATE_HOME/bssh/usage.jsonl
now=$(date -u +%Y-%m-%dT%H:%M:%SZ)

expect() { # want-code description command...
	want=$1 desc=$2
	shift 2
	set +e
	out=$("$@" 2>&1)
	got=$?
	set -e
	if [ "$got" -ne "$want" ]; then
		echo "row 11.4: $desc: exit $got, want $want; output:" >&2
		echo "$out" >&2
		exit 1
	fi
	last=$out
}

expect 3 "no log, bssh installed" python3 "$check"

mkdir -p "$(dirname "$log")"
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":0,"ms":5,"err":"","members":[]}\n' "$now" > "$log"
touch -d '2 days ago' "$log"
expect 3 "a log older than a day" python3 "$check"

printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home ls","rc":1,"ms":40,"err":"bssh: beta: no answer","members":[]}\n' "$now" > "$log"
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":0,"ms":5,"err":"","members":[]}\n' "$now" >> "$log"
expect 2 "a fresh log with one failed run" python3 "$check" --handled "$tmp/handled.txt"
for want in "NOT HANDLED" "bssh: beta: no answer" "1 failed (50%)"; do
	printf '%s\n' "$last" | grep -qF -- "$want" || { echo "row 11.4: the report lacks '$want': $last" >&2; exit 1; }
done

# A mistyped span is an argument error that says what to type, not a traceback.
expect 2 "a span it cannot parse" python3 "$check" --since 24x
printf '%s\n' "$last" | grep -qF -- "is not a duration" || { echo "row 11.4: a bad span does not say what to type: $last" >&2; exit 1; }

key=$(printf 'bssh: beta: no answer' | sha1sum | cut -c1-8)
printf '%s commit abc, TestSomething\n' "$key" > "$tmp/handled.txt"
expect 0 "that error handled" python3 "$check" --handled "$tmp/handled.txt"
printf '%s\n' "$last" | grep -qF -- "covered by commit abc" || { echo "row 11.4: the handled report does not say what covers it: $last" >&2; exit 1; }

printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home cat","rc":1,"ms":9,"err":"bssh: other failure","members":[]}\n' "$now" >> "$log"
expect 2 "a second, unhandled error" python3 "$check" --handled "$tmp/handled.txt"

# The handled key is of the error alone, so the same error class is handled
# whether it came from `bssh home ls` or another command, and is counted once
# with every occurrence.
k2=$(printf 'bssh: other failure' | sha1sum | cut -c1-8)
printf '%s commit def, TestOther\n' "$k2" >> "$tmp/handled.txt"
expect 0 "the second error handled too" python3 "$check" --handled "$tmp/handled.txt"

# The log's timestamps are UTC (RFC3339). A run 20 h old must still count in
# the last day whatever the host's local time zone: parsing them as local time
# dropped it on a UTC-9 host, hiding an unhandled error.
old=$(date -u -d '20 hours ago' +%Y-%m-%dT%H:%M:%SZ)
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home ls","rc":1,"ms":40,"err":"bssh: old failure","members":[]}\n' "$old" > "$log"
TZ=UTC-9 expect 2 "a 20 h old failure on a UTC-9 host" python3 "$check"

# A failed run with no error line (killed, or failed before it printed) is
# still a failure in the rate. It must be listed as an unhandled class too, or
# the check goes green while failures it never named remain.
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":137,"ms":5,"err":"","members":[]}\n' "$now" > "$log"
expect 2 "a failed run with no error line" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "e.g. bssh home" || { echo "row 11.4: the exit-status class does not name an example command: $last" >&2; exit 1; }

# A field of the wrong type is one damaged line (skipped), never a traceback:
# the check must still answer for the whole lines around it.
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":"0","ms":5,"err":"","members":[]}\n' "$now" > "$log"
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":1,"ms":5,"err":5,"members":[]}\n' "$now" >> "$log"
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":0,"ms":5,"err":"","members":[]}\n' "$now" >> "$log"
expect 0 "a wrong-typed field is a damaged line" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "2 damaged lines skipped" || { echo "row 11.4: wrong-typed fields are not counted as damage: $last" >&2; exit 1; }

rm -rf "$log"
PATH=/usr/bin:/bin
export PATH
expect 3 "no log and bssh not installed" python3 "$check"

echo "PASS row 11.4: the usage check reports a day of runs and each unhandled error, and is UNKNOWN without a usable log"

