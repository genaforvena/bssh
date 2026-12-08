#!/bin/sh
# Row 1.5: /<own name> works on every machine, and what programs see there is
# documented.
#
#   tests/harness/row-1.5.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs);
# node2 is beta. After join, /alpha on alpha and /beta on beta are symlinks to
# / (readlink gives /), and a session opened ON BETA (the remote member) still
# has /beta meaning beta's own /. Builtins that keep the path (test -L, cat) see
# it, and programs that resolve it (cd -P, pwd -P) see /.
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
	net2=$(mktemp -d)/home.net
	printf "beta local\nalpha %s\n" "$node1" > "$net2"
	for n in "$node1" "$node2"; do
		docker cp "$BSSH_BIN" "$n:/bssh"
	done
	docker cp "$net" "$node1:/home.net"
	docker cp "$net2" "$node2:/home.net"
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo openssh-sftp-server >/dev/null
		setup_ssh="mkdir -p /home/mesh/.ssh
cat > /home/mesh/.ssh/config <<EOF
Host *
	StrictHostKeyChecking no
	UserKnownHostsFile /dev/null
	IdentityFile /home/mesh/.ssh/id_ed25519
	LogLevel ERROR
EOF
chmod 700 /home/mesh/.ssh
chown -R mesh: /home/mesh"
		docker exec "$n" sh -c "$setup_ssh"
	done

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	# Every member: its own name is a link whose target is /.
	for pair in "$node1:/alpha" "$node2:/beta"; do
		n=${pair%%:*}; p=${pair#*:}
		[ "$(docker exec "$n" readlink "$p")" = / ] || {
			echo "row 1.5: $p on $n is not a link to /" >&2; exit 1; }
	done

	# A session on beta, where the network file names beta local: /beta is
	# beta own /, and programs that resolve it see /.
	got=$(printf "test -L /beta && cat /beta/etc/hostname\ncd /beta && pwd -P\nexit\n" |
		docker exec -u mesh -e HOME=/home/mesh -i "$node2" /bssh /home.net)
	want=$(docker exec "$node2" cat /etc/hostname)
	[ "$got" = "$want
/" ] || {
		echo "row 1.5: session on beta saw:" >&2; echo "$got" >&2
		echo "want $want then /" >&2; exit 1; }
'
echo "PASS row 1.5: /<own name> is a link to / on every machine, and programs that resolve it see /"
