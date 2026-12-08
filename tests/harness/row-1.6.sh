#!/bin/sh
# Row 1.6: during a session started on the driver, a process on the remote
# member reads and writes the driver's files at /<driver> (the reverse
# direction), with no second session, and nothing stays mounted after exit.
#
#   tests/harness/row-1.6.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (the driver,
# where join and the session run); node2 is beta. Inside the session on alpha,
# `ssh beta ...` runs a process on beta: it must see alpha's files at /alpha
# (read and write) and the session must leave no sshfs mount on beta.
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

tmpd=$(mktemp -d)
export tmpd
trap 'rm -rf "$tmpd"' EXIT
# Session input; beta runs the process, so the innermost command is quoted for
# the ssh that the session shell runs.
cat >"$tmpd/cmds" <<EOF
ssh -o BatchMode=yes __NODE2__ 'cat /alpha/etc/hostname; cat /alpha/etc/hostname > /alpha/tmp/from-beta'
exit
EOF

"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo openssh-sftp-server >/dev/null
		setup_ssh="mkdir -p /home/mesh/.ssh
cat > /home/mesh/.ssh/config <<EOF2
Host *
	StrictHostKeyChecking no
	UserKnownHostsFile /dev/null
	IdentityFile /home/mesh/.ssh/id_ed25519
	LogLevel ERROR
EOF2
chmod 700 /home/mesh/.ssh
chown -R mesh: /home/mesh"
		docker exec "$n" sh -c "$setup_ssh"
	done
	alpha_host=$(docker exec "$node1" cat /etc/hostname)

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	# One session on alpha; inside it a process on beta sees alpha at /alpha.
	sed "s/__NODE2__/$node2/" "$tmpd/cmds" > "$tmpd/cmds2"
	got=$(docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net < "$tmpd/cmds2")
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
echo "PASS row 1.6: during a session on alpha, a process on beta read and wrote alpha at /alpha, and nothing stayed mounted"
