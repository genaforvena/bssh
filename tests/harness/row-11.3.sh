#!/bin/sh
# Row 11.3: `bssh usage [--since 24h] [--last N]` prints from the log: runs per
# day, how many failed, the most common errors each with one example command
# and a count, the slowest commands, and who ran them (terminal, service,
# other); --last N lists just the N most recent runs with their exit codes and,
# for a failed one, the log's kept error (--summary adds the rest); an empty or
# missing log says so in one line.
#
#   tests/harness/row-11.3.sh
#
# One throwaway container as an ordinary user (mesh, HOME=/home/mesh), no
# network: this row is about reading the log. The log is
# $XDG_STATE_HOME/bssh/usage.jsonl (design.md, "Usage log"). The known log is
# fixed entries in the design's fields, dated relative to now so --since is
# checked whatever day the test runs, and made read-only so that the `usage`
# runs reading it do not add their own lines.
#
# Checks:
#   - a missing log and an empty one each print one line saying there are no
#     runs, exit 0;
#   - a log with runs on two days: the totals and failures, each day, each
#     error with a count and one example command, the slowest first, who;
#   - --since keeps only the recent runs; a huge one prints one line; a bad
#     value is an error;
#   - a cut line in the log does not stop the summary.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-11.3-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c 'adduser -D mesh'
docker exec -i "$node" sh -s <<'SETUP'
mkdir -p /home/mesh/config /home/mesh/state
printf 'alpha local\n' > /home/mesh/config/home.net
chown -R mesh: /home/mesh
SETUP
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 11.3: $*" >&2; exit 1; }

# usage COMMAND...: run `bssh usage` (plus args) as mesh with the log in
# /home/mesh/state. Prints its output, returns its code.
usage() {
	docker exec -u mesh -e HOME=/home/mesh -e BSSH_CONFIG_DIR=/home/mesh/config \
		-e XDG_STATE_HOME=/home/mesh/state "$node" /bssh usage "$@"
}
log=/home/mesh/state/bssh/usage.jsonl
one_line() { [ "$(printf '%s\n' "$1" | wc -l)" = 1 ] || fail "$2 printed more than one line: $1"; }

# --- a missing log: one line, exit 0 ----------------------------------------
if out=$(usage 2>&1); then rc=0; else rc=$?; fi
[ "$rc" = 0 ] || fail "a missing log exited $rc, want 0: $out"
one_line "$out" "a missing log"
echo "$out" | grep -qi 'no runs' || fail "a missing log does not say there are no runs: $out"

# --- an empty log: the same ------------------------------------------------
docker exec "$node" sh -c 'mkdir -p /home/mesh/state/bssh && : > /home/mesh/state/bssh/usage.jsonl &&
	chown -R mesh: /home/mesh/state'
if out=$(usage 2>&1); then rc=0; else rc=$?; fi
[ "$rc" = 0 ] || fail "an empty log exited $rc, want 0: $out"
one_line "$out" "an empty log"

# --- a known log: fixed entries on two days --------------------------------
# Two runs 48 hours ago and two 2 hours ago, one failure on each day, one error
# twice, one slow run. Dated from now so --since 24h keeps exactly the recent
# pair on any day the test runs. Read-only afterwards: a `usage` run cannot
# append its own line, so the counts below are only the four entries.
docker exec -i "$node" sh -s <<'SETUP'
set -e
now=$(date +%s)
old=$(date -u -d "@$((now - 172800))" +%Y-%m-%dT%H:00:00Z)
recent=$(date -u -d "@$((now - 7200))" +%Y-%m-%dT%H:00:00Z)
{
	printf '{"ts":"%s","who":"tty","net":"home","cmd":"home true","rc":0,"ms":20,"err":"","members":["alpha"]}\n' "$old"
	printf '{"ts":"%s","who":"other","net":"","cmd":"nosuchnet true","rc":1,"ms":5,"err":"bssh: unknown network nosuchnet","members":[]}\n' "$old"
	printf '{"ts":"%s","who":"unit","net":"home","cmd":"home sleep 3","rc":0,"ms":3000,"err":"","members":["alpha"]}\n' "$recent"
	printf '{"ts":"%s","who":"other","net":"","cmd":"nosuchnet ls","rc":1,"ms":6,"err":"bssh: unknown network nosuchnet","members":[]}\n' "$recent"
} > /home/mesh/state/bssh/usage.jsonl
chown -R mesh: /home/mesh/state
chmod 400 /home/mesh/state/bssh/usage.jsonl
chmod 500 /home/mesh/state/bssh
SETUP

out=$(usage) || fail "usage on a known log failed: $out"
echo "$out" | head -n 1 | grep -q '^4 runs, 2 failed$' ||
	fail "the head is not [4 runs, 2 failed]: $out"
[ "$(echo "$out" | grep -c '2 runs, 1 failed')" = 2 ] ||
	fail "want one [2 runs, 1 failed] line per day: $out"
# newest day first: the first day line is the recent one
recent_day=$(docker exec "$node" date -u -d "@$(( $(date +%s) - 7200 ))" +%Y-%m-%d)
first_day=$(echo "$out" | grep -o '[0-9]\{4\}-[0-9][0-9]-[0-9][0-9]' | head -n 1)
[ "$first_day" = "$recent_day" ] || fail "days are not newest first: $out"
echo "$out" | grep -q '2× bssh: unknown network nosuchnet' ||
	fail "the repeated error is not counted 2×: $out"
echo "$out" | grep -q 'nosuchnet true' || fail "the error has no example command: $out"
slow=$(echo "$out" | sed -n '/^slowest:/,$p' | sed -n '2p')
echo "$slow" | grep -q 'home sleep 3' || fail "the slowest line is not home sleep 3: $slow"
echo "$out" | grep -q 'who: program 2, service 1, terminal 1' || fail "the who line is wrong: $out"

# --- --since keeps only the recent runs ------------------------------------
out=$(usage --since 24h) || fail "--since 24h failed: $out"
echo "$out" | head -n 1 | grep -q '^2 runs, 1 failed since ' || fail "--since 24h's head is wrong: $out"
old_day=$(docker exec "$node" date -u -d "@$(( $(date +%s) - 172800 ))" +%Y-%m-%d)
echo "$out" | grep -q "$old_day" && fail "--since 24h kept a run from $old_day: $out"

# a huge --since: nothing recent, one line
out=$(usage --since 1h) || fail "--since 1h failed: $out"
one_line "$out" "--since 1h"
echo "$out" | grep -q '^no runs since ' || fail "--since 1h does not say there are no runs: $out"

# a bad value is an error, not a silent whole log
if usage --since yesterday >/dev/null 2>&1; then fail "--since yesterday was accepted"; fi

# --- --last adds the recent runs, newest first, with exit codes ------------
# A row also carries why a run failed: the log's kept error in
# parentheses (e602ef0), so `--last` says more than the exit code.
out=$(usage --last 2) || fail "--last 2 failed: $out"
echo "$out" | head -n 1 | grep -q '^last:$' ||
	fail "--last 2 is not just the last: section (the totals bury it, #1368): $out"
out=$(usage --last 2 --summary) || fail "--last 2 --summary failed: $out"
echo "$out" | head -n 1 | grep -q '^[0-9]* runs, ' ||
	fail "--last 2 --summary has no totals line: $out"
echo "$out" | grep -q '^last:$' || fail "--last 2 --summary has no last: section: $out"
last=$(echo "$out" | sed -n '/^last:/,$p' | sed -n '2,3p')
n=$(printf '%s\n' "$last" | grep -c .)
test "$n" = 2 || fail "--last 2 did not list exactly 2 runs: $out"
printf '%s\n' "$last" | sed -n '1p' | grep -q 'rc 1 .*nosuchnet ls' ||
	fail "--last 2 does not start with the newest run (nosuchnet ls, rc 1): $out"
printf '%s\n' "$last" | sed -n '1p' | grep -q '(bssh: unknown network nosuchnet)' ||
	fail "--last 2's failed row does not say why (the kept error): $out"
printf '%s\n' "$last" | sed -n '2p' | grep -q 'rc 0 .*home sleep 3' ||
	fail "--last 2's second line is not home sleep 3 with rc 0: $out"
plain=$(usage) || fail "plain usage failed: $plain"
echo "$plain" | grep -q '^last:$' && fail "plain usage grew a last: section: $plain"
if usage --last -1 >/dev/null 2>&1; then fail "--last -1 was accepted"; fi

# --- --only keeps one caller; a flag mistake is one sentence ----------------
# The log has who program 2, service 1, terminal 1 (the who line above).
out=$(usage --only service) || fail "--only service failed: $out"
echo "$out" | head -n 1 | grep -q '^1 runs, 0 failed' || fail "--only service's head is wrong: $out"
echo "$out" | grep -q 'who: service 1$' || fail "--only service's who line is wrong: $out"
echo "$out" | grep -q 'nosuchnet' && fail "--only service kept another caller's run: $out"
if usage --only nobody >/dev/null 2>&1; then fail "--only nobody was accepted"; fi
# --help and an unknown flag: bssh's own lines, never the flag package's dump.
help=$(usage --help 2>&1) || fail "usage --help exited nonzero: $help"
echo "$help" | grep -q '^bssh usage \[--since DURATION\]' || fail "usage --help is not bssh's line: $help"
echo "$help" | grep -q 'Usage of usage' && fail "usage --help printed the flag dump: $help"
for bad in '--fail' '--last 3 --fail'; do
	if out=$(usage $bad 2>&1); then fail "usage $bad was accepted"; fi
	one_line "$out" "usage $bad"
	echo "$out" | grep -q 'no flag .*--since DURATION, --last COUNT, --only WHO and --summary' ||
		fail "usage $bad does not name the flag and the flags it takes: $out"
	echo "$out" | grep -q 'Usage of usage' && fail "usage $bad printed the flag dump: $out"
done

# --- a cut line does not stop the summary ----------------------------------
docker exec "$node" sh -c 'chmod 700 /home/mesh/state/bssh && chown mesh: '"$log"' && chmod 600 '"$log"
docker exec -i "$node" sh -c 'cat >> '"$log" <<'CUT'
{"ts":"2026-12-09T12:00:00Z","who":"ot
CUT
out=$(usage) || fail "a cut line made usage fail: $out"
echo "$out" | head -n 1 | grep -q '^4 runs, 2 failed$' ||
	fail "a cut line changed the counts: $out"

echo "PASS row 11.3: usage summarised the log by day, failures, errors with an example, slowest and who; --since filtered; --last listed the recent runs with their exit codes; an empty or missing log said so in one line"
