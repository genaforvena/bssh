#!/bin/sh
# Row 4.3: a machine that drops mid-session fails in bounded time and works
# again on return.
#
#   tests/harness/row-4.3.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. A session runs a script on alpha:
#
#   1. waits for /tmp/drop (made by the harness),
#   2. reads /beta/etc/hostname under a 120 s timeout -- beta is gone, so
#      this must fail with an error inside the timeout, not hang;
#   3. waits for /tmp/back,
#   4. reads /beta/etc/hostname again under a 120 s timeout -- beta is back,
#      and no repair step may be needed;
#   5. exits.
#
# The harness drops beta with `docker network disconnect` and brings it back
# with `docker network connect`, which is a real machine vanishing, not a
# stopped sshd. Each step's status and the final output are checked.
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
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo openssh-sftp-server coreutils >/dev/null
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

	cat > /tmp/script <<EOF
while [ ! -e /tmp/drop ]; do sleep 1; done
timeout 120 cat /beta/etc/hostname; echo gone: \$?
while [ ! -e /tmp/back ]; do sleep 1; done
timeout 120 cat /beta/etc/hostname; echo back: \$?
exit
EOF
	docker cp /tmp/script "$node1:/tmp/script"
	docker exec "$node1" chown mesh: /tmp/script
	docker exec -u mesh -e HOME=/home/mesh -d "$node1" sh -c "/bssh /home.net /tmp/script > /tmp/session.log 2>&1" || :

	# Wait until the session is fully mounted, including the reverse mount
	# of alpha on beta, then let it go on. Dropping beta mid-mount would test
	# a failed setup, not a machine vanishing under a running session.
	i=0
	while ! docker exec "$node1" sh -c "mount | grep -q \" on /beta \"" ||
		! docker exec "$node2" sh -c "mount | grep -q \" on /alpha \""; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || { echo "row 4.3: the session never finished mounting" >&2; docker exec "$node1" cat /tmp/session.log >&2 || :; exit 1; }
		sleep 1
	done
	# Drop beta first, then let the session read it: a read started before the
	# drop could finish on the still-reachable machine and prove nothing.
	docker network disconnect "$NET" "$node2"
	docker exec "$node1" touch /tmp/drop

	# Wait for the read to give up (or hang) before bringing beta back, so the
	# second read really happens after the return.
	i=0
	while ! docker exec "$node1" grep -q '^gone:' /tmp/session.log; do
		i=$((i + 1))
		[ "$i" -lt 150 ] || { echo "row 4.3: the dropped-machine read never finished" >&2; docker exec "$node1" cat /tmp/session.log >&2 || :; exit 1; }
		sleep 1
	done
	docker network connect "$NET" "$node2"
	docker exec "$node1" touch /tmp/back

	# Wait for the session to end (it must, on its own).
	i=0
	while docker exec "$node1" pidof bssh >/dev/null; do
		i=$((i + 1))
		[ "$i" -lt 120 ] || { echo "row 4.3: session did not end" >&2; exit 1; }
		sleep 1
	done
	log=$(docker exec "$node1" cat /tmp/session.log)
	echo "$log"
	case $log in
		*"gone: 0"*) echo "row 4.3: reading a dropped machine succeeded" >&2; exit 1 ;;
		*"gone: 124"*) echo "row 4.3: reading a dropped machine hung past 120 s" >&2; exit 1 ;;
		*"gone: "*) : ;;
		*) echo "row 4.3: the dropped-machine step never ran" >&2; exit 1 ;;
	esac
	case $log in
		*"back: 0"*) : ;;
		*) echo "row 4.3: the machine did not work again after return" >&2; exit 1 ;;
	esac
'
echo "PASS row 4.3: a dropped machine fails inside 120 s and works again after return with no repair"
