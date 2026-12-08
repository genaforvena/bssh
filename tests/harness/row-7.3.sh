#!/bin/sh
# Row 7.3: every error a person can cause says what to type to fix it.
#
#   tests/harness/row-7.3.sh
#
# Runs in one throwaway container as an ordinary user (mesh, HOME=/home/mesh)
# with two networks in the config directory: one, a single machine, and home,
# alpha here plus beta reached over ssh to this same container. Each mistake
# must name the known networks or the exact command that fixes it:
#
#   - an unknown network name: bssh nosuch, bssh show nosuch, bssh join nosuch
#     all list the known networks;
#   - a network that is not joined yet: the message says `bssh join home`;
#   - a one-machine network needs no sshfs (it mounts nothing);
#   - a network with a remote member and no sshfs: says how to install it.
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
	apk add --no-cache openssh openssh-client >/dev/null
	adduser -D mesh
	echo "mesh:mesh" | chpasswd
	ssh-keygen -A
	mkdir -p /home/mesh/.ssh /home/mesh/.config/bssh
	ssh-keygen -q -t ed25519 -N "" -f /home/mesh/.ssh/id_ed25519
	cp /home/mesh/.ssh/id_ed25519.pub /home/mesh/.ssh/authorized_keys
	printf "Host *\n\tStrictHostKeyChecking no\n\tUserKnownHostsFile /dev/null\n\tLogLevel ERROR\n" > /home/mesh/.ssh/config
	chmod 700 /home/mesh/.ssh
	printf "alpha local\nbeta mesh@localhost\n" > /home/mesh/.config/bssh/home.net
	printf "alpha local\n" > /home/mesh/.config/bssh/one.net
	chown -R mesh: /home/mesh
	/usr/sbin/sshd'
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 7.3: $*" >&2; exit 1; }
run() { docker exec -i -u mesh -e HOME=/home/mesh "$node" "$@"; }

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

# A one-machine network on this machine mounts nothing (design rule 5): with
# no sshfs installed it must still behave like sh, not refuse to start.
docker exec "$node" sh -c 'printf "alpha local\n" > /home/mesh/.config/bssh/one.net; chown mesh: /home/mesh/.config/bssh/one.net'
out=$(printf 'echo one-ok\nexit\n' | run /bssh one 2>&1) || fail "a one-machine network without sshfs failed: $out"
echo "$out" | grep -q "one-ok" || fail "a one-machine network did not run the shell: $out"
echo "$out" | grep -q "sshfs is not installed" && fail "a one-machine network demanded sshfs: $out"

# Now a network with a remote member: pretend it is joined (the entries
# `bssh join` makes) but the container has no sshfs: the session must say how
# to install it, not fail mount by mount with a bare "executable file not found".
docker exec "$node" sh -c 'ln -sfn / /alpha; ln -sfn / /beta'
out=$(printf 'exit\n' | run /bssh home 2>&1) && fail "a session without sshfs succeeded"
echo "$out" | grep -q "sshfs is not installed" || fail "missing sshfs is not named: $out"
echo "$out" | grep -qi "install" || fail "missing sshfs does not say how to install it: $out"

exit 0
