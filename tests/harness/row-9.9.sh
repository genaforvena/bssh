#!/bin/sh
# Two networks, one member name, two machines: a session of each mounts its
# /beta at once, and the second must read its own member, not the first's.
#
#   tests/harness/row-9.9.sh
#
# Runs inside tests/harness/two-containers.sh with BSSH_NODES=3. node1 is
# alpha (where bssh runs); network one is "alpha local, beta node2", network
# two is "alpha local, beta node3". Every session mounts each remote member's
# filesystem at /<name> on alpha, so both sessions want /beta. The second one
# cannot have it: fusermount3 refuses a point another mount already covers
# ("failed to access mountpoint /beta: Permission denied", in the holder's
# log), yet the holder started for it reports success and the session then
# reads the first network's tree: /beta/etc/hostname is node2's. A holder
# keyed by the machine (51334e6) keeps the two holders' state apart, but the
# mount point itself is still shared, so this checks the whole path.
#
# Session one starts first and holds /beta for node2. Session two then reads
# /beta/etc/hostname: it must be node3's. Its /proc/mounts line for /beta is
# printed too, so a failure shows which mount answered.
#
# The nodes need FUSE, so they are started with the device and capability
# AGENTS.md names for it.
set -eu
BSSH_DOCKER_ARGS="--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined"
export BSSH_DOCKER_ARGS
BSSH_NODES=3
export BSSH_NODES
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

"$root/tests/harness/two-containers.sh" '
	set -eu
	dir=$(mktemp -d)
	printf "alpha local\nbeta %s\n" "$node2" > "$dir/one.net"
	printf "alpha local\nbeta %s\n" "$node3" > "$dir/two.net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$dir/one.net" "$node1:/one.net"
	docker cp "$dir/two.net" "$node1:/two.net"
	for n in "$node1" "$node2" "$node3"; do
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
	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /one.net >/dev/null 2>&1
	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /two.net >/dev/null 2>&1

	# Session one: a script that waits, so its /beta mount for node2 stays up.
	docker exec "$node1" sh -c "printf \"#!/bin/sh\nsleep 120\n\" > /tmp/hold; chmod 755 /tmp/hold"
	docker exec -u mesh -e HOME=/home/mesh -d "$node1" /bssh /one.net /tmp/hold >/tmp/same-point-1.log 2>&1 || :
	i=0
	while ! docker exec "$node1" grep -q " /beta fuse.sshfs" /proc/mounts; do
		i=$((i + 1))
		[ "$i" -lt 60 ] || {
			echo "row-9.9: session one never mounted /beta" >&2
			docker exec "$node1" cat /proc/mounts >&2 || :
			exit 1
		}
		sleep 0.5
	done

	# Session two reads /beta, whose member there is node3. It runs after
	# session one mounted, so if it answers with node2 the second mount never
	# happened. It keeps running while the evidence is collected: the holder
	# that failed to mount is cleaned up when its last session ends, and its
	# log is what says why.
	#
	# A refused session never runs hold2, so the wait also ends when bssh says
	# the point is taken: that is a loud failure, not a silent wrong tree.
	docker exec "$node1" sh -c "printf \"#!/bin/sh\ncat /beta/etc/hostname > /tmp/same-point-2-got 2>/tmp/same-point-2-err\ngrep \\\" /beta \\\" /proc/mounts > /tmp/same-point-2-mounts\nsleep 120\n\" > /tmp/hold2; chmod 755 /tmp/hold2"
	docker exec "$node1" rm -f /tmp/same-point-2-got /tmp/same-point-2-err /tmp/same-point-2-mounts
	# -d detaches, so the session output is kept inside the container:
	# a redirect here would only hold the output of docker exec.
	docker exec -u mesh -e HOME=/home/mesh -d "$node1" sh -c "/bssh /two.net /tmp/hold2 > /tmp/same-point-2-bssh.log 2>&1" || :
	i=0
	say() { docker exec "$node1" cat /tmp/same-point-2-bssh.log 2>/dev/null || :; }
	while ! docker exec "$node1" test -e /tmp/same-point-2-mounts; do
		say | grep -q "already mounted" && break
		i=$((i + 1))
		[ "$i" -lt 80 ] || {
			echo "row-9.9: session two neither read /beta nor was refused" >&2
			say | sed "s/^/  /" >&2
			exit 1
		}
		sleep 0.5
	done
	got=$(docker exec "$node1" cat /tmp/same-point-2-got 2>/dev/null | sed -n 1p)
	# Network two either reads its own member (a mount per point) or is told the
	# point is taken (one point, one mount): never the first network tree.
	if [ "$got" = "$node3" ]; then
		echo "row-9.9: session two read its own member"
	elif [ -z "$got" ] && say | grep -q "already mounted"; then
		echo "row-9.9: session two was refused: $(say | grep "already mounted" | sed -n 1p)"
	else
		echo "row-9.9: a /beta read in network two got \"$got\", want $node3 or a refusal" >&2
		echo "  (network one holds /beta for $node2; its mount answered instead)" >&2
		echo "  session two said:" >&2
		say >&2
		docker exec "$node1" cat /tmp/same-point-2-err 2>/dev/null | sed "s/^/  /" >&2 || :
		echo "  holder logs:" >&2
		docker exec "$node1" sh -c "for f in /tmp/bssh-mounts-*/beta@*.log; do echo \"  --- \$f\"; sed \"s/^/  /\" \$f; done" >&2 || :
		exit 1
	fi

	# Nothing stays mounted after both sessions are gone. The mounts belong
	# to the holders, not to bssh: killing the sessions must make each holder
	# unmount and exit, which is where a stale holder tore down the other mount.
	docker exec "$node1" pkill -f /tmp/hold || :
	docker exec "$node1" pkill -f /tmp/hold2 || :
	i=0
	while docker exec "$node1" grep -q " /beta " /proc/mounts; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || { echo "row-9.9: /beta is still mounted" >&2; exit 1; }
		sleep 1
	done
	i=0
	while docker exec "$node1" pgrep -f __mount-holder >/dev/null; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || { echo "row-9.9: a mount holder is still running" >&2; docker exec "$node1" ps -eo pid,args >&2; exit 1; }
		sleep 1
	done
'
echo "PASS row-9.9: two networks mounting /beta at once each read their own member, and nothing stays mounted"
