#!/bin/sh
# Row 11.3, the damaged-log cases: a log that cannot be read whole must not
# stop the summary.
#
#   tests/harness/row-11.3-damaged.sh
#
# One throwaway container as an ordinary user (mesh), no network. The log is
# $XDG_STATE_HOME/bssh/usage.jsonl. Measured on HEAD 8297e3b:
#   - a line longer than ReadLog's 64 KiB limit (maxLine) makes the scan stop:
#     `bssh usage` prints "bufio.Scanner: token too long" and exits 1, losing
#     every run after it. The writer caps a line at 4 KB (design.md, "Usage
#     log"), so such a line is damage, and ReadLog already says a damaged line
#     is "counted in bad and skipped, never fatal" -- one line is not.
#   - an unreadable log (mode 000) is an error, which is fine, but the message
#     must say what the person can do.
#
# Checks:
#   - a 64 KiB+ junk line between whole records: the runs before and after it
#     are still counted, exit 0;
#   - an unreadable log: non-zero, and the message names the log path.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-11.3d-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c 'adduser -D mesh'
docker exec -i "$node" sh -s <<'SETUP'
mkdir -p /home/mesh/config /home/mesh/state/bssh
chown -R mesh: /home/mesh
SETUP
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 11.3 damaged: $*" >&2; exit 1; }
log=/home/mesh/state/bssh/usage.jsonl
usage() {
	docker exec -u mesh -e HOME=/home/mesh -e BSSH_CONFIG_DIR=/home/mesh/config \
		-e XDG_STATE_HOME=/home/mesh/state "$node" /bssh usage
}

# --- a 64 KiB+ junk line does not stop the summary -------------------------
docker exec "$node" sh -c '
set -e
rec="{\"ts\":\"2026-12-09T12:00:00Z\",\"who\":\"tty\",\"net\":\"home\",\"cmd\":\"home true\",\"rc\":0,\"ms\":1,\"err\":\"\",\"members\":[]}"
{ printf "%s\n" "$rec"; head -c 70000 /dev/zero | tr "\0" "a"; printf "\n"; printf "%s\n" "$rec"; } > '"$log"'
'
docker exec "$node" chown mesh: "$log"
docker exec "$node" chmod 600 "$log"
if out=$(usage 2>&1); then rc=0; else rc=$?; fi
[ "$rc" = 0 ] || fail "a 70 KB junk line exited $rc, want 0 (damage is skipped, not fatal): $out"
echo "$out" | head -n 1 | grep -q '^2 runs, 0 failed$' ||
	fail "the runs around the junk line are not both counted: $out"

# --- an unreadable log: an error naming the path ---------------------------
docker exec "$node" chmod 000 "$log"
if out=$(usage 2>&1); then fail "an unreadable log was accepted: $out"; fi
echo "$out" | grep -q "$log" || fail "an unreadable log does not name the log path: $out"

echo "PASS row 11.3 damaged: a 70 KB junk line was skipped and the runs around it counted; an unreadable log failed naming the path"
