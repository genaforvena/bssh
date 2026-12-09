#!/bin/sh
# Row 4.5: a member that is already offline when the session starts.
# Within 20 s bssh says which member it cannot reach and exits; it is never
# silent and never waits on the TCP timeout. The member's address drops
# packets (a listener that accepts and never answers), not refuses them:
# a refusal would fail at once and prove nothing about the timeout.
#
#   tests/harness/row-4.5.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. beta is joined first, then every ssh to it is sent to
# port 2223, where a silent listener accepts the connection and answers
# nothing, and `bssh /home.net` is timed.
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
	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1
	# From here beta is reached at a port that drops the conversation: TCP
	# connects (the kernel answers) but no banner ever comes, as with a
	# sleeping machine whose packets are dropped.
	docker exec -d "$node2" python3 -c "import socket
s=socket.socket(); s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind((\"0.0.0.0\", 2223)); s.listen(5)
held=[]
while True:
    held.append(s.accept())"
	i=0
	while ! docker exec "$node2" python3 -c "import socket; socket.create_connection((\"127.0.0.1\", 2223), 1).close()" 2>/dev/null; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || { echo "row 4.5: the silent listener never started" >&2; exit 1; }
		sleep 1
	done
	docker exec "$node1" sh -c "printf \"\tPort 2223\n\" >> /home/mesh/.ssh/config"
	start=$(date +%s)
	set +e
	docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb "$node1" timeout 40 /bssh /home.net </dev/null > /tmp/row-4.5.log 2>&1
	status=$?
	set -e
	elapsed=$(( $(date +%s) - start ))
	cat /tmp/row-4.5.log
	# The row allows either opening without the member or exiting: what it
	# forbids is silence, a hang, or a mount attempt.
	[ "$status" -ne 124 ] || { echo "row 4.5: bssh hung past 40 s on an offline member" >&2; exit 1; }
	[ "$elapsed" -lt 20 ] || { echo "row 4.5: bssh took ${elapsed}s, more than 20 s" >&2; exit 1; }
	grep -q "beta" /tmp/row-4.5.log || { echo "row 4.5: the error does not say which member" >&2; exit 1; }
	if grep -q "mounting" /tmp/row-4.5.log; then
		echo "row 4.5: bssh went on to mount with a member it could not reach" >&2; exit 1
	fi
'
echo "PASS row 4.5: an offline member is named and fails within 20 s"
