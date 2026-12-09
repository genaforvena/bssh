#!/bin/sh
# Row 11.2, the partial-write case: a short write must not leave a cut line.
#
#   tests/harness/row-11.2-partial.sh
#
# One throwaway container as an ordinary user (mesh), no network. The log
# already holds one whole line, and the bssh run writes its line under
# `ulimit -f 1` (512 bytes): the line is longer than that, so the kernel
# writes 512 bytes and then sends SIGXFSZ. That is the same shape as any
# short write (ENOSPC mid-line, a quota, a full pipe): less of the line is
# stored than was asked for.
#
# The row says logging never changes a run and the log is read by `bssh
# usage` and the plant. So, after the run:
#   - every line of the log is still one whole JSON object (a cut line is
#     not, and poisons every later reader);
#   - the run's exit code is the one it has without the limit (the log's
#     own failure must not kill or change the run);
#   - bssh's own output is unchanged.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-11.2p-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c 'apk add --no-cache jq >/dev/null; adduser -D mesh'
docker exec -i "$node" sh -s <<'SETUP'
mkdir -p /home/mesh/config /home/mesh/state/bssh
chown -R mesh: /home/mesh
chmod 700 /home/mesh/state/bssh
printf '{"ts":"2026-01-01T00:00:00Z","who":"other","net":"","cmd":"seed","rc":0,"ms":1,"err":"","members":[]}\n' \
	> /home/mesh/state/bssh/usage.jsonl
chown mesh: /home/mesh/state/bssh/usage.jsonl
chmod 600 /home/mesh/state/bssh/usage.jsonl
SETUP
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 11.2 partial: $*" >&2; exit 1; }
log=/home/mesh/state/bssh/usage.jsonl
lines() { docker exec "$node" sh -c "wc -l < $1" | tr -d ' '; }
run() {
	docker exec -u mesh -e HOME=/home/mesh -e BSSH_CONFIG_DIR=/home/mesh/config \
		-e XDG_STATE_HOME=/home/mesh/state "$node" "$@"
}

# --- the baseline, in its own state directory: output and exit code -------
# show, with a long network name: its line carries the name in cmd and in err,
# so it is well over 410 bytes.
name=$(printf 'n%.0s' $(seq 1 220))
if out=$(docker exec -u mesh -e HOME=/home/mesh -e BSSH_CONFIG_DIR=/home/mesh/config \
	-e XDG_STATE_HOME=/home/mesh/baseline "$node" /bssh show "$name" 2>&1); then rc=0; else rc=$?; fi
[ "$rc" = 1 ] || fail "the baseline run exited $rc, want 1: $out"
linelen=$(docker exec "$node" sh -c "wc -c < /home/mesh/baseline/bssh/usage.jsonl" | tr -d ' ')

# The log starts with only the seed line, and 512 bytes is the limit, so the
# run's line (linelen bytes) cannot fit: the kernel stores its first part and
# the write reports an error. That is the case under test, so check it is set.
seed=$(docker exec "$node" sh -c "wc -c < $log" | tr -d ' ')
[ $((seed + linelen)) -gt 512 ] ||
	fail "the test does not exercise a short write: seed $seed + line $linelen fits in 512"

# --- the same run under a 512-byte file-size limit -------------------------
docker exec -u mesh -e HOME=/home/mesh -e BSSH_CONFIG_DIR=/home/mesh/config \
	-e XDG_STATE_HOME=/home/mesh/state "$node" \
	sh -c 'ulimit -f 1; /bssh show "$1" >/tmp/out 2>/tmp/err; echo $? >/tmp/rc' sh "$name" || :
gotrc=$(docker exec "$node" cat /tmp/rc)
[ "$gotrc" = "$rc" ] ||
	fail "with the log limit the run exited $gotrc, without it $rc: a log failure changed the run"
gotout=$(docker exec "$node" cat /tmp/out /tmp/err 2>/dev/null || :)
[ "$gotout" = "$out" ] || fail "with the log limit the output changed: [$gotout], want [$out]"

# --- the log is still whole -----------------------------------------------
# Either the line was dropped (the log is the seed line alone) or it was
# written whole; a half line is neither.
# jq refuses a cut last line (an unfinished string), and every line must be
# one object: one seed line, or two.
docker exec "$node" jq -e -c . "$log" >/dev/null ||
	fail "the log holds a cut line: $(docker exec "$node" tail -n 1 "$log")"
after=$(lines "$log")
objs=$(docker exec "$node" jq -s 'length' "$log")
[ "$objs" = "$after" ] || fail "the log has $after lines but $objs JSON objects"
[ "$after" = 1 ] || [ "$after" = 2 ] ||
	fail "the log has $after lines after one run: $(docker exec "$node" tail -n 2 "$log")"
# jq also refuses a cut last line, but say it plainly: every line ends.
last=$(docker exec "$node" sh -c "tail -c 1 $log | od -An -c | tr -d ' '")
[ "$last" = '\n' ] || fail "the log does not end with a newline (last byte: $last): $(docker exec "$node" tail -n 1 "$log")"

echo "PASS row 11.2 partial: a short write left the log whole and the run unchanged"
