#!/bin/sh
# Row 1.1: start two throwaway containers running sshd, then remove them.
#
#   tests/harness/two-containers.sh 'COMMAND'
#
# The command runs with node1 and node2 exported as container names and NET as
# the Docker network they share. A node is named bssh-*, limited to 512 MiB and
# Inside a node, ssh is the system ssh and keys are in /keys (id_ed25519 and
# id_ed25519.pub); sshd accepts that key as root and as mesh, an ordinary user
# with passwordless sudo. Tests run bssh and ssh as mesh, like a real user:
# docker exec -u mesh -e HOME=/home/mesh ... Inside node1: ssh mesh@node2 true.
# Set BSSH_NODES=3 for a third container, node3, on the same network.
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
node3=
[ "${BSSH_NODES:-2}" = 3 ] && node3=bssh-n3-$suffix
tmp=$(mktemp -d "${TMPDIR:-/tmp}/bssh-harness.XXXXXX")
status=1

cleanup() {
	# shellcheck disable=SC2086 # node3 is empty unless a third node was made
	docker rm -f "$node1" "$node2" $node3 >/dev/null 2>&1 || :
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
		${extra:+$extra} \
		-v "$tmp":/keys:ro \
		"$image" sh -c '
			apk add --no-cache openssh-server openssh-client sudo >/dev/null
			adduser -D mesh
			echo "mesh:mesh" | chpasswd
			echo "mesh ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/mesh
			chmod 440 /etc/sudoers.d/mesh
			ssh-keygen -A >/dev/null
			for home in /root /home/mesh; do
				mkdir -p "$home/.ssh"
				cp /keys/id_ed25519.pub "$home/.ssh/authorized_keys"
				chmod 700 "$home/.ssh"
				chmod 600 "$home/.ssh/authorized_keys"
			done
			chown -R mesh: /home/mesh
			# The key in /keys belongs to whoever ran the harness, which is not
			# mesh (uid 1000) when the harness runs on a CI runner. ssh refuses
			# a private key owned by another user, so mesh gets its own copy.
			cp /keys/id_ed25519 /home/mesh/.ssh/id_ed25519
			chown mesh: /home/mesh/.ssh/id_ed25519
			chmod 600 /home/mesh/.ssh/id_ed25519
			mkdir -p /run/sshd
			exec /usr/sbin/sshd -D -e -o PermitRootLogin=prohibit-password -o AllowTcpForwarding=yes' >/dev/null
}

# wait_ready NAME: sshd answers on NAME's port 22.
wait_ready() {
	i=0
	while ! docker exec "$1" sh -c 'nc -z 127.0.0.1 22 2>/dev/null || ssh-keyscan -p 22 127.0.0.1 >/dev/null 2>&1'; do
		i=$((i + 1))
		# A cold Docker host can spend a minute or two in `apk add` before
		# sshd starts, so wait for it rather than failing the whole test.
		[ "$i" -lt 180 ] || { echo "harness: $1 did not start sshd" >&2; docker logs "$1" >&2 || :; return 1; }
		sleep 1
	done
}

start_node "$node1"
start_node "$node2"
wait_ready "$node1"
wait_ready "$node2"
if [ -n "$node3" ]; then
	start_node "$node3"
	wait_ready "$node3"
fi

status=0
# The script runs on the HOST. A bare pkill or killall there kills the host's processes (it has
# killed the whole working session before), so both refuse; use `docker exec NODE pkill`.
guard=$(mktemp -d)
for tool in pkill killall; do
	printf '#!/bin/sh\necho "%s on the host is refused: use docker exec NODE %s" >&2\nexit 99\n' "$tool" "$tool" >"$guard/$tool"
	chmod +x "$guard/$tool"
done
PATH=$guard:$PATH node1=$node1 node2=$node2 node3=$node3 NET=$NET sh -c "$command" || status=$?
rm -rf "$guard"
exit "$status"
