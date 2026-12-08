#!/bin/sh
# Row 2.2: cd, redirects, wildcards, pipes and test work on network paths.
#
#   tests/harness/row-2.2.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs),
# node2 is beta. A session on alpha is fed commands on stdin; every path it
# touches under /beta must behave as the same path does on beta itself: cd keeps
# the network path, a redirect writes through it, a wildcard expands from it, a
# pipe carries data, and test sees files there. Writes are checked on beta
# itself, and the session leaves no sshfs mount behind.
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
	# sshfs, fuse and sudo for join; node1 is the client, node2 the server.
	# A session with a remote member also needs an sftp-server on the driver.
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
	beta_host=$(docker exec "$node2" cat /etc/hostname)

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	# One line of output per command, in order:
	#   pwd                     -> /beta/etc (cd keeps the network path)
	#   cat hostname            -> beta hostname (relative path after cd)
	#   echo /beta/etc/hostn*   -> /beta/etc/hostname (wildcard on a network path)
	#   cat /beta/tmp/redirect  -> x (redirect wrote through the network path)
	#   printf ... | sort | uniq -> a b c (pipe inside the session)
	#   echo hi | cat > ...     -> checked on beta below, not here
	#   cat /beta/tmp/pipe      -> hi
	#   test -f/-d/! -e         -> file dir absent
	expected=$(printf "%s\n" \
		/beta/etc \
		"$beta_host" \
		/beta/etc/hostname \
		x \
		a \
		b \
		c \
		hi \
		file \
		dir \
		absent)

	got=$(printf "%s\n" \
		"cd /beta/etc" \
		"pwd" \
		"cat hostname" \
		"echo /beta/etc/hostn*" \
		"echo x > /beta/tmp/redirect" \
		"cat /beta/tmp/redirect" \
		"printf \"b\\na\\nc\\na\\n\" | sort | uniq" \
		"echo hi | cat > /beta/tmp/pipe" \
		"cat /beta/tmp/pipe" \
		"[ -f /beta/etc/passwd ] && echo file" \
		"[ -d /beta/etc ] && echo dir" \
		"[ ! -e /beta/nonexistent ] && echo absent" \
		"exit" |
		docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net)

	[ "$got" = "$expected" ] || {
		echo "row 2.2: session output differs" >&2
		printf "expected:\n%s\ngot:\n%s\n" "$expected" "$got" >&2
		exit 1
	}
	# The pipe and redirect really landed on beta, not only in a local view.
	[ "$(docker exec "$node2" cat /tmp/pipe)" = hi ] || {
		echo "row 2.2: /tmp/pipe on beta is not hi" >&2; exit 1; }
	[ "$(docker exec "$node2" cat /tmp/redirect)" = x ] || {
		echo "row 2.2: /tmp/redirect on beta is not x" >&2; exit 1; }
	docker exec "$node2" rm -f /tmp/pipe /tmp/redirect

	sleep 1
	if docker exec "$node1" mount | grep -q sshfs; then
		echo "row 2.2: sshfs mount left after the session" >&2
		exit 1
	fi
'
echo "PASS row 2.2: cd, redirects, wildcards, pipes and test worked on /beta, and the mount was gone after"
