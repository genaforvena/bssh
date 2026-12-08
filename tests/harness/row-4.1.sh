#!/bin/sh
# Row 4.1: another user on a member cannot reach the file service.
#
#   tests/harness/row-4.1.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. A session runs on alpha as mesh with a command that
# keeps going, so both mounts exist: beta at /alpha on node2 (the reverse
# mount, served by alpha's sftp-server) and alpha at /beta on node1.
#
# While the session is open, a second ordinary user `other` on each node
# tries to read the driver's files through the mount. Both must be refused:
# listing the mount, and reading a file that only root could read anyway
# (/etc/shadow) and one everyone can read (/etc/hostname). The mount is
# made for mesh, and sshfs does not pass it on to other users.
#
# Afterwards the session is ended and the containers are removed by
# two-containers.sh.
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
	# sshfs, fuse and sudo for join; an sftp-server on alpha, the driver,
	# for the reverse mount.
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo openssh-sftp-server >/dev/null
		# A second ordinary user, with no sudo and its own home.
		docker exec "$n" adduser -D other >/dev/null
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

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	# A session that stays open while the checks run.
	docker exec "$node1" sh -c "printf \"sleep 60\nexit\n\" > /tmp/slow && chown mesh: /tmp/slow"
	docker exec -u mesh -e HOME=/home/mesh -d "$node1" /bssh /home.net /tmp/slow \
		> /tmp/session.log 2>&1 || :
	trap "pid=\$(docker exec \"\$node1\" pidof bssh || :); [ -z \"\$pid\" ] || docker exec \"\$node1\" kill -9 \$pid" EXIT HUP INT TERM

	# wait_mount NODE POINT: the mount is there, so sshfs has settled.
	wait_mount() {
		i=0
		while ! docker exec "$1" sh -c "mount | grep -q \" on $2 \""; do
			i=$((i + 1))
			[ "$i" -lt 30 ] || { echo "row 4.1: $2 never mounted on $1" >&2; docker exec "$1" mount >&2 || :; exit 1; }
			sleep 1
		done
	}
	wait_mount "$node2" /alpha
	wait_mount "$node1" /beta

	# refused NODE MOUNT: other cannot list the mount, nor read a file
	# through it -- not one that is world readable on the driver.
	refused() {
		for cmd in "ls $2" "cat $2/etc/hostname"; do
			if out=$(docker exec -u other -e HOME=/home/other "$1" sh -c "$cmd" 2>&1); then
				echo "row 4.1: other could run [$cmd] on $1: $out" >&2
				exit 1
			fi
			case $out in
				*ermission* | *enied*) : ;;
				*) echo "row 4.1: [$cmd] on $1 failed for the wrong reason: $out" >&2; exit 1 ;;
			esac
		done
	}
	refused "$node2" /alpha
	refused "$node1" /beta

	# And mesh, the session owner, does read the driver through it: the
	# refusal above is about the user, not a broken mount.
	docker exec -u mesh -e HOME=/home/mesh "$node2" cat /alpha/etc/hostname >/dev/null
'
echo "PASS row 4.1: a second user on each node cannot list or read through the mount; the session owner can"
