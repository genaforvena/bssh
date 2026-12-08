#!/bin/sh
# Row 1.3: after join, /<machine> shows that machine's whole filesystem during
# a session.
#
#   tests/harness/row-1.3.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs);
# node2 is beta. A session on alpha is fed commands on stdin; inside it,
# /beta/etc/hostname must be beta's hostname (rather than alpha's), a write goes
# through /beta, and the session leaves no sshfs mount behind.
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
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	# sshfs, fuse and sudo for join; node1 is the client, node2 the server.
	# A session with a remote member also needs an sftp-server on the driver.
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo openssh-sftp-server >/dev/null
	done
	docker exec "$node1" sh -c "
		mkdir -p /home/mesh/.ssh
		cat > /home/mesh/.ssh/config <<EOF
Host *
	StrictHostKeyChecking no
	UserKnownHostsFile /dev/null
	IdentityFile /home/mesh/.ssh/id_ed25519
	LogLevel ERROR
EOF
		chmod 700 /home/mesh/.ssh
		chown -R mesh: /home/mesh"
	docker exec "$node2" hostname > /tmp/beta-hostname

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	# hostname(1) is not in busybox: read it from /etc/hostname instead.
	got=$(printf "cat /beta/etc/hostname\ntest -f /beta/etc/passwd || exit 3\ncat /beta/etc/hostname > /beta/tmp/from-alpha\nexit\n" |
		docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net)
	[ "$got" = "$(cat /tmp/beta-hostname)" ] || {
		echo "row 1.3: /beta/etc/hostname gave $got" >&2; exit 1; }
	docker exec "$node2" cat /tmp/from-alpha | cmp -s - /tmp/beta-hostname || {
		echo "row 1.3: could not write through /beta" >&2; exit 1; }

	sleep 1
	if docker exec "$node1" mount | grep -q sshfs; then
		echo "row 1.3: sshfs mount left after the session" >&2; exit 1
	fi
'
echo "PASS row 1.3: /<machine> showed the whole remote filesystem inside a session, and the mount was gone after"
