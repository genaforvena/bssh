#!/bin/sh
# Row 8.2: resizing the window reaches the program on the other member.
#
#   tests/harness/row-8.2.sh
#
# In a real terminal (script(1) gives bssh a pty), on beta reached over SSH,
# a program that reports its terminal size must see a new size after the pty
# is resized. The resize is done from inside the session with `stty` on the
# pty that script(1) made, so it is a real window size change, not a guess:
#
#   - before the resize, `stty size` on beta prints the size the pty started
#     with (24 rows, 80 columns);
#   - after `stty rows 40 cols 132` on the pty, `stty size` on beta prints
#     "40 132", so the change reached the program there.
#
# Needs FUSE for the remote mount (AGENTS.md).
export BSSH_DOCKER_ARGS="--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined"
set -eu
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
		docker exec "$n" apk add --no-cache util-linux sshfs fuse3 sudo openssh-sftp-server >/dev/null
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
	# script(1) makes a pty of the given size; stty on it changes that size
	# while bssh runs, exactly as dragging a window edge does.
	{
		sleep 2
		printf "stty size\n"; sleep 2
		printf "stty rows 40 cols 132\n"; sleep 1
		printf "stty size\n"; sleep 2
		printf "exit\n"; sleep 1
	} | docker exec -i -u mesh -e HOME=/home/mesh -e TERM=xterm "$node1" \
		script -qec "stty rows 24 cols 80; /bssh /home.net" /dev/null > /tmp/row-8.2-out 2>&1 || :
	sed "s/\r//g" /tmp/row-8.2-out | cat -v > /tmp/row-8.2-clean
	if ! grep -q "^24 80$" /tmp/row-8.2-clean; then
		echo "row 8.2: the program did not start at the pty size:" >&2
		cat /tmp/row-8.2-clean >&2; exit 1
	fi
	if ! grep -q "^40 132$" /tmp/row-8.2-clean; then
		echo "row 8.2: the resize did not reach the program:" >&2
		cat /tmp/row-8.2-clean >&2; exit 1
	fi
'
echo "PASS row 8.2: a window resize reached the program on the other member"
