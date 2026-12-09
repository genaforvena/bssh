#!/bin/sh
# Row 9.5: `bssh join NAME` over several members joins the reachable ones, names
# the unreachable ones, exits non-zero, and running it again later finishes only
# those.
#
#   tests/harness/row-9.5.sh
#
# Runs inside tests/harness/two-containers.sh with BSSH_NODES=3. node1 is alpha
# (where bssh runs), node2 is beta, node3 is gamma. All three are named in the
# network file; gamma is made unreachable by a silent listener on port 2223
# (TCP connects, nothing answers: a machine that drops packets, as row 9.1
# uses), then the port override is removed and the listener stopped.
#
# First join, gamma unreachable:
#   - exits non-zero, within the timeout, and names gamma;
#   - beta is joined (its own name links to / and alpha's directory exists);
# Second join, gamma back:
#   - exits 0, says beta is already joined and creates on gamma;
#   - gamma now has its entries too.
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
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\ngamma %s\n" "$node2" "$node3" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	for n in "$node1" "$node2" "$node3"; do
		docker exec "$n" apk add --no-cache sudo python3 >/dev/null
	done
	# sshOptions: alpha reaches beta and gamma. The gamma port line is kept
	# apart so it can be removed when gamma returns.
	sshBase="Host *
	 StrictHostKeyChecking no
	 UserKnownHostsFile /dev/null
	 IdentityFile /home/mesh/.ssh/id_ed25519
	 LogLevel ERROR"
	docker exec "$node1" sh -c "
		mkdir -p /home/mesh/.ssh
		printf \"$sshBase\n\" > /home/mesh/.ssh/config
		chmod 700 /home/mesh/.ssh
		chown -R mesh: /home/mesh"
	gammaPort="Host $node3
	 Port 2223"

	# Silent listener on gamma: it accepts and answers nothing, and records
	# its pid so it can be stopped by pid.
	docker exec -d "$node3" python3 -c "import os, socket
s = socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind((\"0.0.0.0\", 2223)); s.listen(5)
open(\"/tmp/listener.pid\", \"w\").write(str(os.getpid()))
held = []
while True:
    held.append(s.accept())"
	i=0
	while ! docker exec "$node3" python3 -c "import socket; socket.create_connection((\"127.0.0.1\", 2223), 1).close()" 2>/dev/null; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || { echo "row 9.5: the silent listener never started" >&2; exit 1; }
		sleep 1
	done
	docker exec "$node1" sh -c "printf \"$gammaPort\n\" >> /home/mesh/.ssh/config"

	# join: run bssh join on alpha under a timeout, print its output and set
	# join_status; fails the row if it hung.
	join() {
		set +e
		docker exec -u mesh -e HOME=/home/mesh "$node1" timeout 120 /bssh join /home.net \
			</dev/null > /tmp/9.5-join.log 2>&1
		join_status=$?
		set -e
		cat /tmp/9.5-join.log
		[ "$join_status" -ne 124 ] || { echo "row 9.5: join hung past 120 s" >&2; exit 1; }
	}

	# First join: gamma is unreachable.
	join
	[ "$join_status" -ne 0 ] || { echo "row 9.5: join exited 0 with gamma unreachable" >&2; exit 1; }
	grep -q gamma /tmp/9.5-join.log || { echo "row 9.5: join did not name gamma" >&2; exit 1; }
	docker exec "$node2" sh -c "test -d /alpha && test -L /beta" ||
		{ echo "row 9.5: beta was not joined while gamma was unreachable" >&2; exit 1; }

	# Gamma returns: no port override, no listener.
	docker exec "$node1" sh -c "
		printf \"$sshBase\n\" > /home/mesh/.ssh/config
		chown mesh: /home/mesh/.ssh/config"
	pid=$(docker exec "$node3" cat /tmp/listener.pid)
	docker exec "$node3" kill "$pid"
	i=0
	while docker exec "$node3" kill -0 "$pid" 2>/dev/null; do
		i=$((i + 1))
		[ "$i" -lt 10 ] || { echo "row 9.5: the listener did not stop" >&2; exit 1; }
		sleep 1
	done

	# Second join: only gamma is left to do.
	join
	[ "$join_status" -eq 0 ] || { echo "row 9.5: the second join exited $join_status" >&2; exit 1; }
	grep -q "beta: already joined" /tmp/9.5-join.log ||
		{ echo "row 9.5: the second join did not say beta was already joined" >&2; exit 1; }
	docker exec "$node3" sh -c "test -d /alpha && test -L /gamma" ||
		{ echo "row 9.5: gamma was not joined on the second run" >&2; exit 1; }
'
echo "PASS row 9.5: join names an unreachable member, exits non-zero, joins the reachable ones, and a second run finishes only the rest"
