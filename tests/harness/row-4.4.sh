#!/bin/sh
# Row 4.4: recursive commands over / terminate.
#
#   tests/harness/row-4.4.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. In a session, / contains both machines' trees, and
# each tree contains the other: /alpha on beta is beta's own /, so /beta/
# alpha is / again. A recursive walk must not follow that forever.
#
# The session runs `find / -name hostname` and `du -s /` under a timeout.
# Both must end on their own -- the timeout is the failure witness, not a
# pass -- and find must still see ordinary files deep in the tree, so a walk
# that terminates because it skipped everything does not pass.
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
	# for the reverse mount. timeout and findutils for the walk.
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo openssh-sftp-server coreutils findutils >/dev/null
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

	# A marker only reachable by descending past the mounts, so a walk that
	# stops at the first mount does not count as having walked the tree.
	docker exec "$node1" sh -c "mkdir -p /home/mesh/deep && echo found > /home/mesh/deep/marker && chown -R mesh: /home/mesh/deep"

	# Each command gets 120 s; the session starts both mounts, which can
	# take a few seconds. find exits 1 on unreadable /proc entries, which is
	# not the row concern, so only the command timeout (124) fails.
	run_walk() {
		status=0
		printf "%s\nexit\n" "$1" |
			docker exec -u mesh -e HOME=/home/mesh -i "$node1" timeout 180 /bssh /home.net > /tmp/walk.out 2> /tmp/walk.err || status=$?
		case $status in
			0|1) : ;;
			*) echo "row 4.4: [$1] did not terminate (status $status):" >&2
			   cat /tmp/walk.out /tmp/walk.err >&2; exit 1 ;;
		esac
	}

	run_walk "timeout 120 find / -name marker"
	grep -q "/home/mesh/deep/marker" /tmp/walk.out || {
		echo "row 4.4: find did not reach the marker:" >&2
		cat /tmp/walk.out >&2
		exit 1
	}
	run_walk "timeout 120 du -s / >/dev/null"
'
echo "PASS row 4.4: find / and du -s / terminate on their own and find reaches a marker below the mounts"
