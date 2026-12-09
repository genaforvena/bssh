#!/bin/sh
# Row 9.1: offline members. With one of three members unreachable (an address
# that drops packets), `bssh NAME COMMAND` and an interactive session open
# within 20 s, name the missing member once, and work with the others; a path
# under the missing one fails at once with "<member> is offline".
#
#   tests/harness/row-9.1.sh
#
# Runs inside tests/harness/two-containers.sh with BSSH_NODES=3. node1 is alpha
# (where bssh runs), node2 is beta, node3 is gamma. All three are joined while
# reachable; then ssh to gamma is sent to port 2223, where a silent listener
# inside gamma accepts the connection and answers nothing -- a machine whose
# packets are dropped, not one that refuses them (a refusal would fail at once
# and prove nothing about the timeout).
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
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\ngamma %s\n" "$node2" "$node3" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	for n in "$node1" "$node2" "$node3"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo openssh-sftp-server python3 >/dev/null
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
	# Join all three while gamma is still reachable.
	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null \
		|| { echo "row 9.1: join failed" >&2; exit 1; }
	# From here gamma is reached at a port that drops the conversation: TCP
	# connects (the kernel answers) but no banner ever comes.
	docker exec -d "$node3" python3 -c "import socket
s=socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind((\"0.0.0.0\", 2223)); s.listen(5)
held=[]
while True:
    held.append(s.accept())"
	i=0
	while ! docker exec "$node3" python3 -c "import socket; socket.create_connection((\"127.0.0.1\", 2223), 1).close()" 2>/dev/null; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || { echo "row 9.1: the silent listener never started" >&2; exit 1; }
		sleep 1
	done
	docker exec "$node1" sh -c "printf \"Host $node3\n\tPort 2223\n\" >> /home/mesh/.ssh/config"

	# timed: run bssh on alpha under a timeout, and fail if it was cut, did
	# not succeed, or took 20 s or more. Prints its output.
	timed() {
		log=$1; shift
		start=$(date +%s)
		set +e
		docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb "$node1" timeout 40 /bssh "$@" </dev/null > "$log" 2>&1
		status=$?
		set -e
		elapsed=$(( $(date +%s) - start ))
		cat "$log"
		[ "$status" -ne 124 ] || { echo "row 9.1: bssh hung past 40 s" >&2; exit 1; }
		[ "$status" -eq 0 ] || { echo "row 9.1: bssh exited $status with one member offline" >&2; exit 1; }
		[ "$elapsed" -lt 20 ] || { echo "row 9.1: bssh took ${elapsed}s, more than 20 s" >&2; exit 1; }
	}

	# A command: the other two members work, and gamma, never mentioned, is
	# not named at all (the notice comes only when something touches it).
	timed /tmp/9.1-cmd.log /home.net "cat /alpha/etc/hostname; cat /beta/etc/hostname"
	grep -q "$node2" /tmp/9.1-cmd.log || { echo "row 9.1: the command did not run on beta" >&2; exit 1; }
	! grep -q gamma /tmp/9.1-cmd.log || { echo "row 9.1: gamma named for a command that never touched it" >&2; exit 1; }

	# A path under the missing member fails at once with "<member> is offline",
	# not after a TCP timeout.
	start=$(date +%s)
	set +e
	docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb "$node1" timeout 15 /bssh /home.net "cat /gamma/etc/hostname" </dev/null > /tmp/9.1-offline.log 2>&1
	status=$?
	set -e
	elapsed=$(( $(date +%s) - start ))
	cat /tmp/9.1-offline.log
	[ "$status" -ne 0 ] || { echo "row 9.1: reading /gamma succeeded while gamma was offline" >&2; exit 1; }
	[ "$status" -ne 124 ] || { echo "row 9.1: a path under the offline member hung past 15 s" >&2; exit 1; }
	grep -q "gamma is offline" /tmp/9.1-offline.log || { echo "row 9.1: the error does not say \"gamma is offline\"" >&2; exit 1; }
	[ "$elapsed" -lt 15 ] || { echo "row 9.1: the offline path took ${elapsed}s" >&2; exit 1; }

	# A command that never touches the missing member is not told about it:
	# a mistyped path must be blamed on the path, not on the sleeping machine.
	docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb "$node1" timeout 15 /bssh /home.net "cat /alpha/etc/hostname; cat /nosuch/etc/hostname" </dev/null > /tmp/9.1-unrelated.log 2>&1 || true
	cat /tmp/9.1-unrelated.log
	! grep -q "gamma is offline" /tmp/9.1-unrelated.log || { echo "row 9.1: an unrelated command was told gamma is offline" >&2; exit 1; }

	# An interactive session: opens within 20 s, works with the others.
	start=$(date +%s)
	set +e
	printf "cat /beta/etc/hostname\nexit\n" |
		docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb -i "$node1" timeout 40 /bssh /home.net > /tmp/9.1-interactive.log 2>&1
	status=$?
	set -e
	elapsed=$(( $(date +%s) - start ))
	cat /tmp/9.1-interactive.log
	[ "$status" -ne 124 ] || { echo "row 9.1: the interactive session hung past 40 s" >&2; exit 1; }
	[ "$status" -eq 0 ] || { echo "row 9.1: the interactive session exited $status" >&2; exit 1; }
	[ "$elapsed" -lt 20 ] || { echo "row 9.1: the interactive session took ${elapsed}s, more than 20 s" >&2; exit 1; }
	grep -q "$node2" /tmp/9.1-interactive.log || { echo "row 9.1: the interactive session did not run on beta" >&2; exit 1; }
	# A bare shell names the missing member at the start, exactly once.
	[ "$(grep -c "gamma is offline" /tmp/9.1-interactive.log)" -eq 1 ] || { echo "row 9.1: the interactive session did not name gamma once at the start" >&2; exit 1; }
'
echo "PASS row 9.1: one offline member of three is left out silently, the others work, and its paths fail at once naming it"
