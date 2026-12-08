#!/bin/sh
# Row 8.1: terminals. Through a real terminal (script(1) gives bssh a pty),
# on another member:
#
#   - `tty` succeeds: the command there has a terminal;
#   - a full-screen program (vi) draws its screen, takes single keys (an
#     inserted line) and returns to the shell on `:q!`.
#
# The shell first enters beta's tree (cd /beta/tmp), so every command below
# runs on beta, not on the driver: the prompt says beta, and the programs are
# beta's. The checks read what is on the screen, not exit status. Two
# containers: alpha is the driver (local), beta a member reached over SSH.
#
#   tests/harness/row-8.1.sh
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
		docker exec "$n" apk add --no-cache util-linux vim sshfs fuse3 sudo openssh-sftp-server >/dev/null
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
	# bssh runs as mesh on node1, with a pty from script(1) and keys fed in:
	#   cd /beta/tmp        every command after this runs on beta
	#   tty                 must print a terminal device
	#   vi /tmp/x<Enter>    the editor draws
	#   ihello<Esc>         takes single keys
	#   :q!<Enter>          back to the shell
	#   exit
	{
		sleep 2
		printf "cd /beta/tmp\n"; sleep 2
		printf "tty\n"; sleep 2
		printf "vi /tmp/x\n"; sleep 2
		printf "ihello\033"; sleep 1
		printf ":q!\n"; sleep 2
		printf "exit\n"; sleep 1
	} | docker exec -i -u mesh -e HOME=/home/mesh -e TERM=xterm \
		"$node1" script -qec "/bssh /home.net" /dev/null > /tmp/row-8.1-out 2>&1 || :
	sed "s/\r//g" /tmp/row-8.1-out | cat -v > /tmp/row-8.1-clean
	# beta is the machine shown, so the commands below ran there.
	if ! grep -q "beta:/beta/tmp" /tmp/row-8.1-clean; then
		echo "row 8.1: the shell did not enter beta:" >&2
		cat /tmp/row-8.1-clean >&2; exit 1
	fi
	# tty printed a /dev path, so a terminal really reached the command.
	if ! grep -q "^/dev/" /tmp/row-8.1-clean; then
		echo "row 8.1: tty did not succeed on the member:" >&2
		cat /tmp/row-8.1-clean >&2; exit 1
	fi
	# vi drew the inserted text on the screen.
	if ! grep -q "hello" /tmp/row-8.1-clean; then
		echo "row 8.1: the editor did not draw the inserted text:" >&2
		cat /tmp/row-8.1-clean >&2; exit 1
	fi
	# Back at the prompt after :q!: a prompt follows the editor.
	if [ "$(grep -c "beta:/beta/tmp" /tmp/row-8.1-clean)" -lt 3 ]; then
		echo "row 8.1: the shell did not return after the editor quit:" >&2
		cat /tmp/row-8.1-clean >&2; exit 1
	fi
'
echo "PASS row 8.1: a real terminal on another member ran tty and a full-screen editor"
