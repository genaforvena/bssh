#!/bin/sh
# Row 11.2: logging never changes a run: an unwritable or missing log directory,
# a full disk or a read-only home leaves the command's output, exit code and
# speed as they were; 20 runs at once never interleave or cut a line; the file is
# readable only by its user and holds no file contents.
#
#   tests/harness/row-11.2.sh
#
# One throwaway container as an ordinary user (mesh, HOME=/home/mesh), no
# network: this row is about the usage log, not about sessions. /dev/shm is a
# 1 MiB tmpfs, filled up for the full-disk case. The log is
# $XDG_STATE_HOME/bssh/usage.jsonl (design.md, "Usage log").
#
# Checks:
#   - a run writes one line, valid JSON, in a file only its user can read;
#   - a command that prints a file's contents leaves its output in the log-free
#     zone: the marker appears on stdout, never in the log;
#   - a full /dev/shm, an unwritable state directory, a missing one and an
#     unwritable home leave stdout, stderr, exit code and duration as before;
#   - 20 runs at once give exactly 20 whole lines, one per run;
#   - a run killed with SIGKILL mid-way never leaves a cut line behind;
#   - a newline and non-ASCII in a command word stay one valid JSON line, and a
#     200-byte cut never splits a character.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-11.2-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

# 1 MiB of /dev/shm: the full-disk case fills a small tmpfs, as a full disk would,
# without needing a mount capability.
docker run -d --name "$node" --memory 512m --cpus 1 --shm-size=1m "$image" sleep infinity >/dev/null
docker exec "$node" sh -c 'apk add --no-cache jq >/dev/null; adduser -D mesh'
docker exec -i "$node" sh -s <<'SETUP'
mkdir -p /home/mesh/config /home/mesh/state /home/ro /home/ro-state
printf 'alpha local\n' > /home/mesh/config/home.net
printf 'SECRET-FILE-CONTENT-9c1\n' > /home/mesh/secret
chown -R mesh: /home/mesh
chmod 555 /home/ro /home/ro-state
SETUP
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 11.2: $*" >&2; exit 1; }

# run_env STATE_HOME HOME COMMAND...: run bssh as mesh with that state home
# (omitted when empty) and home. It prints the run's output and returns its code.
run_env() {
	st=$1 home=$2
	shift 2
	set -- "$@"
	if [ -n "$st" ]; then
		docker exec -u mesh -e HOME="$home" -e BSSH_CONFIG_DIR=/home/mesh/config \
			-e XDG_STATE_HOME="$st" "$node" "$@"
	else
		docker exec -u mesh -e HOME="$home" -e BSSH_CONFIG_DIR=/home/mesh/config \
			"$node" "$@"
	fi
}

log=/home/mesh/state/bssh/usage.jsonl
lines() { docker exec "$node" sh -c "wc -l < $1" | tr -d ' '; }
check_json() { docker exec "$node" jq -e . "$1" >/dev/null || fail "$2 is not valid JSON: $(docker exec "$node" cat "$1")"; }
# whole: every line is one JSON object with exactly the design's fields. Two
# writes spliced into one line would still parse as JSON (the second half's
# braces), but its fields would be wrong or missing; a cut line would not
# parse at all. (ts is the run's start, written at its end, so the times of
# parallel runs are not in order and are not checked.)
whole() {
	docker exec "$node" jq -e -s '
		length > 0 and
		all(.[]; (keys | sort) == ["cmd", "err", "members", "ms", "net", "rc", "ts", "who"])
	' "$log" >/dev/null || fail "$1: a line is cut or interleaved: $(docker exec "$node" cat "$log")"
}

# --- a normal run logs one well-formed line, privately ----------------------
if out=$(run_env /home/mesh/state /home/mesh /bssh home true 2>&1); then rc=0; else rc=$?; fi
[ "$rc" = 0 ] || fail "a plain local run failed ($rc): $out"
docker exec "$node" test -s "$log" || fail "no usage log after a run (design.md: one line per run)"
check_json "$log" "the usage log"
[ "$(lines "$log")" = 1 ] || fail "one run wrote $(lines "$log") lines"
perm=$(docker exec "$node" stat -c '%a %U' "$log")
[ "$perm" = "600 mesh" ] || fail "the log is $perm, not 600 mesh"
perm=$(docker exec "$node" stat -c '%a' /home/mesh/state/bssh)
[ "$perm" = 700 ] || fail "the log directory is $perm, not 700"

# --- the log holds no file contents ----------------------------------------
out=$(run_env /home/mesh/state /home/mesh /bssh home cat /home/mesh/secret 2>&1) ||
	fail "cat through the session failed: $out"
echo "$out" | grep -q SECRET-FILE-CONTENT-9c1 || fail "the file's contents did not reach stdout: $out"
if docker exec "$node" grep -q SECRET-FILE-CONTENT-9c1 "$log"; then
	fail "the log holds the file's contents: $(docker exec "$node" cat "$log")"
fi

# --- the baseline: output and code of a run that fails and one that prints --
if base=$(run_env /home/mesh/state /home/mesh /bssh nosuchnet true 2>&1); then baserc=0; else baserc=$?; fi
[ "$baserc" = 1 ] || fail "the baseline run exited $baserc, want 1: $base"
if basehi=$(run_env /home/mesh/state /home/mesh /bssh home echo hi 2>&1); then basehirc=0; else basehirc=$?; fi
echo "$basehi" | grep -qx hi || fail "the baseline echo did not print hi: $basehi"

# same_output STATE_HOME HOME WHAT EXPECTED-OUT EXPECTED-RC COMMAND...:
# the run must print exactly the baseline output, exit the baseline code, and
# finish well under a hang bound.
same_output() {
	st=$1 home=$2 what=$3 want=$4 wantrc=$5
	shift 5
	start=$(date +%s)
	if out=$(run_env "$st" "$home" "$@" 2>&1); then rc=0; else rc=$?; fi
	took=$(($(date +%s) - start))
	[ "$out" = "$want" ] || fail "$what changed the output: got [$out], want [$want]"
	[ "$rc" = "$wantrc" ] || fail "$what changed the exit code: got $rc, want $wantrc"
	[ "$took" -le 5 ] || fail "$what made a trivial run take ${took}s, a hang"
}

# --- an unwritable state directory -----------------------------------------
same_output /home/ro-state /home/mesh \
	"an unwritable log directory" "$base" "$baserc" /bssh nosuchnet true

# --- a missing state directory ---------------------------------------------
same_output /home/mesh/state/deep/missing /home/mesh \
	"a missing log directory" "$base" "$baserc" /bssh nosuchnet true

# --- an unwritable home, no state directory named --------------------------
same_output "" /home/ro \
	"a read-only home" "$base" "$baserc" /bssh nosuchnet true

# --- a full disk -----------------------------------------------------------
docker exec "$node" sh -c 'mkdir -p /dev/shm/state && chown mesh: /dev/shm/state &&
	dd if=/dev/zero of=/dev/shm/fill bs=64k 2>/dev/null || true'
same_output /dev/shm/state /home/mesh \
	"a full disk" "$basehi" "$basehirc" /bssh home echo hi
docker exec "$node" rm -f /dev/shm/fill

# --- 20 runs at once: 20 whole lines, one per run --------------------------
before=$(lines "$log")
i=1
while [ "$i" -le 20 ]; do
	(run_env /home/mesh/state /home/mesh /bssh "badnet$i" true >/dev/null 2>&1 || :) &
	i=$((i + 1))
done
wait
after=$(lines "$log")
[ "$((after - before))" = 20 ] || fail "20 runs at once wrote $((after - before)) lines, want 20"
check_json "$log" "the log after 20 parallel runs"
whole "after 20 parallel runs"
i=1
while [ "$i" -le 20 ]; do
	n=$(docker exec "$node" jq -r --arg m "badnet$i true" -s '[.[] | select(.cmd == $m)] | length' "$log")
	[ "$n" = 1 ] || fail "run $i appears $n times, want exactly 1 whole line"
	i=$((i + 1))
done

# --- a run killed mid-way leaves no cut line ------------------------------
before=$(lines "$log")
docker exec -u mesh -e HOME=/home/mesh -e BSSH_CONFIG_DIR=/home/mesh/config \
	-e XDG_STATE_HOME=/home/mesh/state "$node" \
	sh -c '/bssh home sleep 5 >/dev/null 2>&1 & p=$!; sleep 1; kill -9 $p; wait $p || :' || :
check_json "$log" "the log after a SIGKILLed run"
whole "after a SIGKILLed run"
[ "$(lines "$log")" = "$before" ] ||
	fail "a killed run wrote a partial line: $(docker exec "$node" tail -n 1 "$log")"

# --- newline and non-ASCII in a command word: still one valid line ---------
before=$(lines "$log")
run_env /home/mesh/state /home/mesh /bssh home echo "$(printf 'a\nb')" 'héllo' >/dev/null 2>&1 || :
[ "$(( $(lines "$log") - before ))" = 1 ] || fail "a run with a newline in a word did not write one line"
check_json "$log" "the log after a newline in a command word"
last=$(docker exec "$node" tail -n 1 "$log")
[ "$(docker exec -i "$node" jq -r .cmd <<EOF | wc -l
$last
EOF
)" = 1 ] || fail "the cmd field of the last line spans lines: $last"
docker exec "$node" sh -c "tail -n 1 $log | jq -r .cmd" | grep -q 'héllo' ||
	fail "the non-ASCII word is missing from cmd: $last"

# A word longer than the cut: the kept part must be valid UTF-8.
long=$(printf 'é%.0s' $(seq 1 300))
run_env /home/mesh/state /home/mesh /bssh home echo "$long" >/dev/null 2>&1 || :
docker exec "$node" sh -c "tail -n 1 $log | jq -r .cmd" | iconv -f utf-8 -t utf-8 >/dev/null 2>&1 ||
	fail "the 200-byte cut split a character: $(docker exec "$node" tail -n 1 "$log")"

echo "PASS row 11.2: logging left every run's output, code and speed alone; 20 parallel runs wrote 20 whole private lines with no file contents"
