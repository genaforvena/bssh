#!/bin/sh
# Row 7.2: `bssh new NAME` and `bssh add NAME MEMBER SSH-DESTINATION` create and
# extend a network without editing files by hand.
#
#   tests/harness/row-7.2.sh
#
# Runs in one throwaway container as an ordinary user (mesh, HOME=/home/mesh).
# The names are examples (alpha, beta, gamma); the real owner's network is
# never used.
#
#   - `bssh new work` creates work.net, and `bssh networks` then lists work;
#   - `bssh add work alpha local` adds the machine you type on;
#   - `bssh add work beta nobody@192.0.2.1` adds an SSH destination;
#   - `bssh show work` prints both members in the order they were added;
#   - a second `bssh new work` must not silently overwrite the file;
#   - `bssh add` to an unknown network must not create it by accident.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-7.2-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c '
	adduser -D mesh
	mkdir -p /home/mesh/.config/bssh
	chown -R mesh: /home/mesh'
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 7.2: $*" >&2; exit 1; }
run() { docker exec -u mesh -e HOME=/home/mesh "$node" "$@"; }
conf=/home/mesh/.config/bssh

out=$(run /bssh new work 2>&1) || fail "bssh new work failed: $out"
run test -f "$conf/work.net" || fail "bssh new work did not create $conf/work.net"

out=$(run /bssh networks 2>&1) || fail "bssh networks failed: $out"
echo "$out" | grep -qx work || fail "bssh networks does not list the new network work: $out"

out=$(run /bssh add work alpha local 2>&1) || fail "bssh add work alpha local failed: $out"
out=$(run /bssh add work beta nobody@192.0.2.1 2>&1) || fail "bssh add work beta nobody@192.0.2.1 failed: $out"

out=$(run /bssh show work 2>&1) || fail "bssh show work failed after add: $out"
echo "$out" | grep -q alpha || fail "show does not name alpha after add: $out"
echo "$out" | grep -q beta || fail "show does not name beta after add: $out"
# Only the numbered member lines, and the name after "N. ": error text below
# them repeats member names and would match first otherwise.
order=$(echo "$out" | sed -n "s/^ *[0-9][0-9]*\\. \\([a-z][a-z]*\\) .*/\\1/p")
[ "$order" = "$(printf "alpha\nbeta")" ] || fail "show does not keep the order members were added: $out"
echo "$out" | grep -q "nobody@192.0.2.1" || fail "show lost beta's SSH destination: $out"

before=$(run cat "$conf/work.net")
out=$(run /bssh new work 2>&1) && fail "a second bssh new work succeeded; it should refuse to overwrite"
[ "$(run cat "$conf/work.net")" = "$before" ] || fail "a refused bssh new still changed work.net"

out=$(run /bssh add nosuch alpha local 2>&1) && fail "bssh add to an unknown network succeeded"
run test ! -e "$conf/nosuch.net" || fail "bssh add to nosuch created nosuch.net"
echo "$out" | grep -q work || fail "the unknown-network error does not list the known network work: $out"

exit 0
