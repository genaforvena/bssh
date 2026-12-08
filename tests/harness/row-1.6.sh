#!/bin/sh
# Row 1.6: during a session, a remote machine sees the driver at /<driver>
# (the reverse direction).
#
#   tests/harness/row-1.6.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (the driver,
# where join is run); node2 is beta. A session is opened ON BETA (the remote
# member): inside it /alpha must show alpha's whole filesystem, read and
# write, and the session must leave no sshfs mount on beta.
#
# The nodes need FUSE, so they are started with the device and capability
# AGENTS.md names for it.
set -eu
BSSH_DOCKER_ARGS="--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined"
export BSSH_DOCKER_ARGS
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\n" "$node2" > "$net"
	net2=$(mktemp -d)/home.net
	printf "beta local\nalpha %s\n" "$node1" > "$net2"
	for n in "$node1" "$node2"; do
		docker cp "$BSSH_BIN" "$n:/bssh"
	done
	docker cp "$net" "$node1:/home.net"
	docker cp "$net2" "$node2:/home.net"
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo >/dev/null
		setup_ssh="mkdir -p /home/mesh/.ssh
cat > /home/mesh/.ssh/config <<EOF
Host *
	StrictHostKeyChecking no
	UserKnownHostsFile /dev/null
	IdentityFile /home/mesh/.ssh/id_ed25519
	LogLevel ERROR
EOF
chmod 700 /home/mesh/.ssh
chown -R mesh: /home/mesh"
		docker exec "$n" sh -c "$setup_ssh"
	done
	alpha_host=$(docker exec "$node1" cat /etc/hostname)

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	# Session on beta: /alpha is alpha /, readable and writable.
	got=$(printf "cat /alpha/etc/hostname\ntest -f /alpha/etc/passwd || exit 3\ncat /alpha/etc/hostname > /alpha/tmp/from-beta\nexit\n" |
		docker exec -u mesh -e HOME=/home/mesh -i "$node2" /bssh /home.net)
	[ "$got" = "$alpha_host" ] || {
		echo "row 1.6: /alpha/etc/hostname on beta gave $got, want $alpha_host" >&2; exit 1; }
	docker exec "$node1" cat /tmp/from-beta > /tmp/row-1.6-got
	printf "%s\n" "$alpha_host" > /tmp/row-1.6-want
	if ! cmp -s /tmp/row-1.6-got /tmp/row-1.6-want; then
		echo "row 1.6: could not write through /alpha from beta" >&2; exit 1
	fi
	docker exec "$node1" rm -f /tmp/from-beta

	sleep 1
	if docker exec "$node2" mount | grep -q sshfs; then
		echo "row 1.6: sshfs mount left on beta after the session" >&2; exit 1
	fi
'
echo "PASS row 1.6: a session on beta saw alpha at /alpha, read and wrote through it, and the mount was gone after"
