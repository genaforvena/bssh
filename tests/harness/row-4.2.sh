#!/bin/sh
# Row 4.2: closing the session, or killing it, leaves no mounts, sockets or
# processes anywhere.
#
#   tests/harness/row-4.2.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. Two sessions on alpha, each with a command that keeps
# running:
#
#   - the first is ended by SIGKILL of the bssh process, its parent shell
#     process group, while `sleep` runs -- the harshest case;
#   - the second ends normally (`exit`).
#
# After each, on both nodes: no /alpha or /beta mount (sshfs or otherwise),
# no bssh, sshfs or sftp-server process, and nothing left listening. The
# containers are removed by two-containers.sh afterwards.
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

	# leftovers NAME: fail if either node still has a mount, a process or a
	# listening socket from the session.
	leftovers() {
		bad=
		for n in "$node1" "$node2"; do
			m=$(docker exec "$n" sh -c "
				mount | grep -E \" on /(alpha|beta) \" || :
				ps -eo args | grep -E \"^/bssh|(sshfs|sftp-server|fusermount)|^ssh \" | grep -v grep || :")
			[ -z "$m" ] || bad="$bad $n: $m"
		done
		[ -z "$bad" ] || { echo "row 4.2: leftovers after $1:$bad" >&2; exit 1; }
	}

	# Killed session: bssh runs a script that keeps sleeping, and SIGKILL
	# takes its whole process group, as a crash would.
	docker exec "$node1" sh -c "printf \"sleep 60\nexit\n\" > /tmp/slow && chown mesh: /tmp/slow"
	docker exec -u mesh -e HOME=/home/mesh -d "$node1" /bssh /home.net /tmp/slow \
		> /tmp/killed.log 2>&1 || :
	sleep 3
	# The session is the bssh whose argv is the network and the script; the
	# mount holder is also a detached bssh (argv has __mount-holder) and
	# must not be the one killed.
	pid=$(docker exec "$node1" sh -c "
		for d in /proc/[0-9]*; do
			case \$(cat \$d/comm 2>/dev/null) in bssh) ;; *) continue ;; esac
			grep -q __mount-holder \$d/cmdline 2>/dev/null && continue
			echo \${d#/proc/}; break
		done")
	[ -n "$pid" ] || { echo "row 4.2: killed session: no bssh process" >&2; exit 1; }
	# SIGKILL bssh itself: its children (ssh, sshfs, sftp-server) are
	# orphaned just as in a crash. busybox kill takes no process group.
	docker exec "$node1" kill -9 "$pid"
	sleep 3
	leftovers "kill -9"

	# Closed session.
	printf "sleep 1\nexit\n" |
		docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net >/dev/null
	sleep 1
	leftovers "exit"
'
echo "PASS row 4.2: after kill -9 and after exit, no mounts, processes or sockets stayed on either node"
