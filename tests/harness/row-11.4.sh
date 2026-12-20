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

# A failed run with no error line (killed, or a command that failed by its own
# exit code) is still a failure in the rate, but it is not a bssh error: it is
# listed apart ("command exit") and never RED, or the check stays RED over the
# owner's `exit 3` forever.
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":137,"ms":5,"err":"","members":[]}\n' "$now" > "$log"
expect 0 "a failed run with no error line" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "command exit" || { echo "row 11.4: the exit-status class is not listed apart: $last" >&2; exit 1; }
printf '%s\n' "$last" | grep -qF -- "1 failed (100%)" || { echo "row 11.4: the exit-status run left the failure rate: $last" >&2; exit 1; }
printf '%s\n' "$last" | grep -qF -- "e.g. bssh home" || { echo "row 11.4: the exit-status class does not name an example command: $last" >&2; exit 1; }

# The network-named-like-a-member hint is where a command ran, not a failure:
# `router hostname` exits 0, so it must not turn the check RED.
printf '{"ts":"%s","who":"tty","net":"router","cmd":"router hostname","rc":0,"ms":9,"err":"bssh: router is both a network and a member of it; a bare command runs in the driver'"'"'s shell, not on router, and exits with that shell'"'"'s status: for router, use /router/... or open the shell with bssh router and cd /router","members":[]}\n' "$now" > "$log"
expect 0 "the network-named-like-a-member hint" python3 "$check" --network router
printf '%s\n' "$last" | grep -qF -- "warning" || { echo "row 11.4: the hint is not listed as a warning: $last" >&2; exit 1; }

# A program's own line on a run that succeeded is a warning too, whatever it
# says: `home tmux --version` exits 0 (the shell's status), and tmux's usage
# line is not a bssh error. Only a failed run's line is a task.
printf '{"ts":"%s","who":"unit","net":"home","cmd":"home tmux --version; echo rc=$?","rc":0,"ms":4,"err":"usage: tmux [-2CDlNuVv] [-c shell-command] [-f file] [-L socket-name]","members":[]}\n' "$now" > "$log"
expect 0 "a program's usage line on a successful run" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "warning" || { echo "row 11.4: the usage line is not listed apart: $last" >&2; exit 1; }
printf '{"ts":"%s","who":"unit","net":"home","cmd":"home tmux -X","rc":1,"ms":4,"err":"usage: tmux [-2CDlNuVv]","members":[]}\n' "$now" > "$log"
expect 2 "the same line on a failed run" python3 "$check"

# A run on a fixture network is a test, not the owner: it stays in the log but
# is not reported, and with --network only the configured names count.
printf '{"ts":"%s","who":"unit","net":"/tmp/one.net","cmd":"/tmp/one.net cat /nope/f","rc":1,"ms":5,"err":"","members":[]}\n' "$now" > "$log"
printf '{"ts":"%s","who":"unit","net":"home","cmd":"home ls","rc":1,"ms":5,"err":"bssh: router: no answer","members":[]}\n' "$now" >> "$log"
expect 2 "a fixture network beside a real one" python3 "$check" --network home
printf '%s\n' "$last" | grep -qF -- "1 runs in the last 1d" || { echo "row 11.4: the fixture run was counted: $last" >&2; exit 1; }
printf '%s\n' "$last" | grep -qF -- "bssh: router: no answer" || { echo "row 11.4: the real error was lost: $last" >&2; exit 1; }

# An "epoch TS" line in the handled file ignores rows older than it (a settled
# class cannot keep the check RED), while a class after it still turns RED.
old=$(date -u -d '3 hours ago' +%Y-%m-%dT%H:%M:%SZ)
printf '{"ts":"%s","who":"tty","net":"home","cmd":"home old","rc":1,"ms":5,"err":"bssh: old class","members":[]}\n' "$old" > "$log"
printf '{"ts":"%s","who":"tty","net":"home","cmd":"home new","rc":1,"ms":5,"err":"bssh: new class","members":[]}\n' "$now" >> "$log"
printf 'epoch %s\n' "$(date -u -d '1 hour ago' +%Y-%m-%dT%H:%M:%SZ)" > "$tmp/epoch.txt"
expect 2 "an epoch ignores the old class, keeps the new one" python3 "$check" --handled "$tmp/epoch.txt"
printf '%s\n' "$last" | grep -qF -- "bssh: new class" || { echo "row 11.4: the new class after the epoch is not RED: $last" >&2; exit 1; }
if printf '%s\n' "$last" | grep -qF -- "bssh: old class"; then echo "row 11.4: a class before the epoch is still reported: $last" >&2; exit 1; fi
k=$(printf 'bssh: new class' | sha1sum | cut -c1-8)
printf '%s commit xyz, TestNew\n' "$k" >> "$tmp/epoch.txt"
expect 0 "the new class handled" python3 "$check" --handled "$tmp/epoch.txt"

# A fixture network whose net field is only its bare name ("two" for
# /tmp/two.net) is still a test: only a configured network is the owner's.
# Without --network the configured ones are read from the bssh config dir.
mkdir -p "$tmp/config/bssh"
printf 'alpha local\n' > "$tmp/config/bssh/home.net"
printf '{"ts":"%s","who":"unit","net":"two","cmd":"/tmp/two.net true","rc":1,"ms":0,"err":"bssh: fixture failure","members":[]}\n' "$now" > "$log"
printf '{"ts":"%s","who":"unit","net":"home","cmd":"home ls","rc":1,"ms":5,"err":"bssh: real failure","members":[]}\n' "$now" >> "$log"
expect 2 "a fixture's bare name beside a configured network" env XDG_CONFIG_HOME=$tmp/config python3 "$check"
printf '%s\n' "$last" | grep -qF -- "1 runs in the last 1d" || { echo "row 11.4: the bare fixture name was counted: $last" >&2; exit 1; }
printf '%s\n' "$last" | grep -qF -- "bssh: real failure" || { echo "row 11.4: the configured network's error was lost: $last" >&2; exit 1; }

# A bssh line on a run that succeeded ("router is offline" while the command
# still ran) is a warning, printed apart, never RED; the same line on a failed
# run is a task.
printf '{"ts":"%s","who":"tty","net":"home","cmd":"home uptime","rc":0,"ms":5,"err":"bssh: router is offline","members":[]}\n' "$now" > "$log"
expect 0 "an offline warning on a successful run" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "warning" || { echo "row 11.4: the warning is not listed apart: $last" >&2; exit 1; }
printf '{"ts":"%s","who":"tty","net":"home","cmd":"home uptime","rc":1,"ms":5,"err":"bssh: router is offline","members":[]}\n' "$now" > "$log"
expect 2 "the same line on a failed run" python3 "$check"
# A member left out by a failed mount keeps the mount's reason in parentheses
# (offline.go): the same warning, so a successful run that names it is not RED.
printf '{"ts":"%s","who":"tty","net":"home","cmd":"home","rc":0,"ms":5,"err":"bssh: beta is offline (fusermount3: mount failed: Operation not permitted)","members":[]}\n' "$now" > "$log"
expect 0 "an offline warning with the mount's reason" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "warning" || { echo "row 11.4: the reason form is not listed apart: $last" >&2; exit 1; }


# "running on <member>" (design rule 4) says where a command ran, not that it
# failed: on a successful run it is a warning too, and on a failed one it does
# not hide the real error.
printf '{"ts":"%s","who":"unit","net":"home","cmd":"home /beta/bin/uptime","rc":0,"ms":2,"err":"bssh: /beta/bin/uptime: running on beta","members":[]}\n' "$now" > "$log"
expect 0 "a running-on notice on a successful run" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "warning" || { echo "row 11.4: the running-on notice is not a warning: $last" >&2; exit 1; }
printf '{"ts":"%s","who":"unit","net":"home","cmd":"home /no/such","rc":1,"ms":2,"err":"bssh: /no/such: running on beta","members":[]}\n' "$now" > "$log"
expect 2 "the same notice on a failed run" python3 "$check"

# A field of the wrong type is one damaged line (skipped), never a traceback:
# the check must still answer for the whole lines around it.
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":"0","ms":5,"err":"","members":[]}\n' "$now" > "$log"
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":1,"ms":5,"err":5,"members":[]}\n' "$now" >> "$log"
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":0,"ms":5,"err":"","members":[]}\n' "$now" >> "$log"
expect 0 "a wrong-typed field is a damaged line" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "2 damaged lines skipped" || { echo "row 11.4: wrong-typed fields are not counted as damage: $last" >&2; exit 1; }

# JSON true is not an exit code: Python's bool is an int subclass, so `rc` typed
# with isinstance alone listed the run as "exit status True" and counted it as
# a failure, where "0" is damage. Non-zero JSON numbers are still exit codes.
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":true,"ms":5,"err":"","members":[]}\n' "$now" > "$log"
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":1.5,"ms":5,"err":"","members":[]}\n' "$now" >> "$log"
expect 0 "JSON true and 1.5 as exit codes" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "2 damaged lines skipped" || { echo "row 11.4: a bool or float rc is not damage: $last" >&2; exit 1; }
printf '{"ts":"%s","who":"tty","net":"home","cmd":"bssh home","rc":3,"ms":5,"err":"","members":[]}\n' "$now" >> "$log"
expect 0 "a plain exit code beside them" python3 "$check"
printf '%s\n' "$last" | grep -qF -- "exit status 3" || { echo "row 11.4: a real exit code was dropped: $last" >&2; exit 1; }

# A fixture file named like the owner's network logs "net":"home"; only the
# command keeps the path. It is a test, not the owner's use.
printf '{"ts":"%s","who":"unit","net":"home","cmd":"/tmp/x/home.net -c true","rc":1,"ms":5,"err":"bssh: fixture only","members":[]}\n' "$now" > "$log"
expect 0 "a fixture file named home is not the owner's use" python3 "$check" --network home

# A command word with a slash is not a network file: only a .net path is a
# fixture network. Skipping every slashed word hid the owner's own runs
# ("./count.sh", "/bin/uptime") as "test network or binary".
printf '{"ts":"%s","who":"tty","net":"home","cmd":"./count.sh f.txt","rc":1,"ms":5,"err":"bssh: real script failure","members":[]}\n' "$now" > "$log"
expect 2 "a script path is real use, not a fixture network" python3 "$check" --network home
printf '%s\n' "$last" | grep -qF -- "bssh: real script failure" || { echo "row 11.4: a slashed command word was skipped as a test: $last" >&2; exit 1; }

# A bare .net word is a network found in the config dir, which is the owner's:
# `bssh home.net ...` (14 real runs) is not a fixture and must not be skipped.
# Only an absolute path outside the config dir is a test's network file.
printf '{"ts":"%s","who":"tty","net":"home","cmd":"home.net echo hi","rc":1,"ms":5,"err":"bssh: real bare-net failure","members":[]}\n' "$now" > "$log"
expect 2 "a bare .net name of the owner's network is real use" env BSSH_CONFIG_DIR=$tmp/config/bssh python3 "$check" --network home
printf '%s\n' "$last" | grep -qF -- "bssh: real bare-net failure" || { echo "row 11.4: a bare .net name of the owner's network was skipped: $last" >&2; exit 1; }

rm -rf "$log"
PATH=/usr/bin:/bin
export PATH
expect 3 "no log and bssh not installed" python3 "$check"

echo "PASS row 11.4: the usage check reports a day of runs and each unhandled error, and is UNKNOWN without a usable log"

