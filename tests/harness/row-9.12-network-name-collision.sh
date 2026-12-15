#!/bin/sh
# Row 9.12: a member named like its own network.
#
#   tests/harness/row-9.12-network-name-collision.sh
#
# Nothing refuses a member called `net` in the network `net`, and nothing
# should: the network file is the person's. But every line that names the
# machines must then stay true. It was not (breaker, HEAD 384fc44): the new
# "the network's own name is no command" hint ran before the member branch,
# so `net` typed as a command in a `net` session said "net is the network,
# not a command" while `/net` stood right there as a machine.
#
# One throwaway container as an ordinary user; the joined entries are the
# symlinks `bssh join` makes, so no sshfs and no FUSE are needed here.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-9.12-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c '
	adduser -D mesh
	mkdir -p /home/mesh/.config/bssh
	printf "alpha local\nnet local\n" > /home/mesh/.config/bssh/net.net
	ln -sfn / /alpha
	ln -sfn / /net
	chown -R mesh: /home/mesh'
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 9.12: $*" >&2; exit 1; }
run() { docker exec -i -u mesh -e HOME=/home/mesh "$node" "$@"; }

# show must list the machine `net` under the network `net`, not hide it.
out=$(run /bssh show net 2>&1) || fail "bssh show net failed: $out"
echo "$out" | grep -q '/net\b' || fail "show does not list the member /net: $out"

# In the session the word `net` is the machine: the fix must say `cd /net`,
# not that net is the network.
out=$(printf 'net; echo st=$?\nexit\n' | run /bssh net 2>&1) || fail "session failed: $out"
echo "$out" | grep -q 'st=127' || fail "typing net as a command did not fail with 127: $out"
echo "$out" | grep -q 'cd /net' || fail "net as a command does not say to cd /net: $out"
echo "$out" | grep -q 'is the network' && fail "net as a command claims net is the network, though /net is a machine: $out"

exit 0
