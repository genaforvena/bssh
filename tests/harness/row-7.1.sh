#!/bin/sh
# Row 7.1: `bssh` with no arguments lists the networks, where they are kept and
# what to type next; `bssh networks` and `bssh show NAME` print the file path,
# members, lookup order, and for each member whether it is reachable and joined.
#
#   tests/harness/row-7.1.sh
#
# Runs in one throwaway container as an ordinary user (mesh, HOME=/home/mesh),
# because this row is about what a newcomer sees. The config directory holds
# one two-machine network, home.net, with a member that cannot be reached:
#
#   - `bssh networks` prints home;
#   - `bssh` with no arguments names the config directory, lists home, and says
#     to run `bssh join`;
#   - `bssh show home` prints the file path, both members in lookup order, and
#     for each one whether it is reachable and joined. It must not hang on the
#     unreachable member.
#
# The names are examples; the real owner's network is never used.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-7.1-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c '
	apk add --no-cache openssh-client >/dev/null
	adduser -D mesh
	mkdir -p /home/mesh/.config/bssh
	printf "alpha local\nbeta nobody@192.0.2.1\n" > /home/mesh/.config/bssh/home.net
	chown -R mesh: /home/mesh'
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 7.1: $*" >&2; exit 1; }
run() { docker exec -u mesh -e HOME=/home/mesh "$node" "$@"; }

out=$(run /bssh networks 2>&1) || fail "bssh networks failed: $out"
echo "$out" | grep -qx home || fail "bssh networks did not print home: $out"

# bssh alone is the overview, not an error: it exits 0 and says what to type.
out=$(run /bssh 2>&1) || fail "bssh with no arguments failed: $out"
echo "$out" | grep -q home || fail "bssh with no arguments does not list the network home: $out"
echo "$out" | grep -q "/home/mesh/.config/bssh" || fail "bssh with no arguments does not say where networks are kept: $out"
echo "$out" | grep -q "bssh join" || fail "bssh with no arguments does not say to run bssh join: $out"

out=$(timeout 30 docker exec -u mesh -e HOME=/home/mesh "$node" /bssh show home 2>&1) ||
	fail "bssh show home failed: $out"
echo "$out" | grep -q "/home/mesh/.config/bssh/home.net" || fail "show does not print the file path: $out"
echo "$out" | grep -q alpha || fail "show does not name the member alpha: $out"
echo "$out" | grep -q beta || fail "show does not name the member beta: $out"
# Lookup order: alpha's member line comes before beta's. Only the numbered
# member lines count; the joined check's error text can name a member again.
order=$(echo "$out" | sed -nE 's/^  [0-9]+\. ([^ ]+) .*/\1/p' | tr '\n' ' ')
[ "$order" = "alpha beta " ] || fail "show does not keep the file's lookup order: $out"
echo "$out" | grep -qi reachable || fail "show does not say whether each member is reachable: $out"
echo "$out" | grep -qi joined || fail "show does not say whether each member is joined: $out"

