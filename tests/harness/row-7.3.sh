#!/bin/sh
# Row 7.3: every error a person can cause says what to type to fix it.
#
#   tests/harness/row-7.3.sh
#
# Runs in one throwaway container as an ordinary user (mesh, HOME=/home/mesh)
# with one network, home, in the config directory. Each mistake must name the
# known networks or the exact command that fixes it:
#
#   - an unknown network name: bssh nosuch, bssh show nosuch, bssh join nosuch
#     all list the known network home;
#   - a network that is not joined yet: the message says `bssh join home`.
#
# The real owner's network is never used.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-7.3-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c '
	adduser -D mesh
	mkdir -p /home/mesh/.config/bssh
	printf "alpha local\n" > /home/mesh/.config/bssh/home.net
	chown -R mesh: /home/mesh'
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 7.3: $*" >&2; exit 1; }
run() { docker exec -u mesh -e HOME=/home/mesh "$node" "$@"; }

out=$(run /bssh nosuch 2>&1) && fail "bssh nosuch succeeded"
echo "$out" | grep -q home || fail "unknown network error does not list the known network home: $out"

out=$(run /bssh show nosuch 2>&1) && fail "bssh show nosuch succeeded"
echo "$out" | grep -q home || fail "show unknown network does not list home: $out"

out=$(run /bssh join nosuch 2>&1) && fail "bssh join nosuch succeeded"
echo "$out" | grep -q home || fail "join unknown network does not list home: $out"

# home exists but is not joined: /alpha is absent, so a session must say to run
# `bssh join home` rather than failing with a mount error.
out=$(printf 'exit\n' | run /bssh home 2>&1) && fail "a session on an unjoined network succeeded"
echo "$out" | grep -q "bssh join home" || fail "unjoined network does not say to run bssh join home: $out"

# Now pretend the network is joined (the entries `bssh join` makes) but the
# container has no sshfs: the session must say how to install it, not fail
# mount by mount with a bare "executable file not found".
docker exec "$node" sh -c 'ln -sfn / /alpha'
out=$(printf 'exit\n' | run /bssh home 2>&1) && fail "a session without sshfs succeeded"
echo "$out" | grep -q "sshfs is not installed" || fail "missing sshfs is not named: $out"
echo "$out" | grep -qi "install" || fail "missing sshfs does not say how to install it: $out"

exit 0
