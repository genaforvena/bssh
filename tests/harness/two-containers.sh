#!/bin/sh
# Row 1.1: start two throwaway containers running sshd, then remove them.
#
#   tests/harness/two-containers.sh 'COMMAND'
#
# The command runs with node1 and node2 exported as container names and NET as
# the Docker network they share. A node is named bssh-*, limited to 512 MiB and
# 1 CPU, and is removed afterwards even when the command fails. The containers
# stay inside the safety rules in AGENTS.md: never privileged, never a host bind
# mount.
#
# Inside a node, ssh is the system ssh and keys are in /keys (id_ed25519 and
# id_ed25519.pub); each node's sshd accepts that key as root. Nodes reach each
# other by container name, so inside node1: ssh node2 true.
#
# Exit status is the command's, or 1 when a node never became ready.
set -eu

[ $# -eq 1 ] || { echo "usage: $0 'COMMAND'" >&2; exit 2; }
command=$1
image=${BSSH_IMAGE:-alpine:latest}
extra=${BSSH_DOCKER_ARGS:-}
suffix=$$-$(date +%s)
NET=bssh-net-$suffix
node1=bssh-n1-$suffix
node2=bssh-n2-$suffix
tmp=$(mktemp -d "${TMPDIR:-/tmp}/bssh-harness.XXXXXX")
status=1

cleanup() {
	docker rm -f "$node1" "$node2" >/dev/null 2>&1 || :
	docker network rm "$NET" >/dev/null 2>&1 || :
	rm -rf "$tmp"
}
trap cleanup EXIT HUP INT TERM

ssh-keygen -q -t ed25519 -N '' -f "$tmp/id_ed25519"
chmod 644 "$tmp/id_ed25519.pub"
docker network create "$NET" >/dev/null

start_node() {
	docker run -d --name "$1" --hostname "$1" --network "$NET" \
		--memory 512m --cpus 1 \
		$extra \
		-v "$tmp":/keys:ro \
		"$image" sh -c '
			apk add --no-cache openssh-server openssh-client >/dev/null
			ssh-keygen -A >/dev/null
			mkdir -p /root/.ssh /run/sshd
			cp /keys/id_ed25519.pub /root/.ssh/authorized_keys
			chmod 700 /root/.ssh
			chmod 600 /root/.ssh/authorized_keys
			exec /usr/sbin/sshd -D -e -o PermitRootLogin=prohibit-password' >/dev/null
}

# wait_ready NAME: sshd answers on NAME's port 22.
wait_ready() {
	i=0
	while ! docker exec "$1" sh -c 'nc -z 127.0.0.1 22 2>/dev/null || ssh-keyscan -p 22 127.0.0.1 >/dev/null 2>&1'; do
		i=$((i + 1))
		[ "$i" -lt 60 ] || { echo "harness: $1 did not start sshd" >&2; docker logs "$1" >&2 || :; return 1; }
		sleep 1
	done
}

start_node "$node1"
start_node "$node2"
wait_ready "$node1"
wait_ready "$node2"

status=0
node1=$node1 node2=$node2 NET=$NET sh -c "$command" || status=$?
exit "$status"
