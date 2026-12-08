#!/bin/sh
# Row 8.3: Ctrl-C and Ctrl-D reach the program on another member, not bssh,
# and the session stays open across them. Through a real terminal (script(1)
# gives bssh a pty), on beta:
#
#   - sleep 30, interrupted by Ctrl-C, must end and the shell run the next
#     command;
#   - cat, ended by Ctrl-D, must end and the shell run the next command;
#   - the prompt must come back after each, and `exit` ends the session.
#
# The shell first enters beta's tree (cd /beta/tmp), so every command below
# runs on beta, not on the driver. The checks read what is on the screen, not
# exit status. Two containers: alpha is the driver (local), beta a member
# reached over SSH.
#
#   tests/harness/row-8.3.sh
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
	# bssh runs as mesh on node1, with a pty from script(1) and keys fed in.
	# Every command after the cd runs on beta:
	#   cd /beta/tmp
	#   sleep 30        a long command, interrupted by Ctrl-C
	#   <Ctrl-C>        must end the command, not bssh
	#   echo after      the session is still open and runs it
	#   cat             reads until end of input
	#   <Ctrl-D>        must end cat, not the session
	#   echo again      still open
	#   exit            ends the session
	# The last Ctrl-D is at the prompt, but the ^D echo from cat is read again by
	# the line editor once cat exits, so the second ^D deletes instead of
	# ending the session: exit ends it deterministically. The sleeps after
	# Ctrl-C and cat are long enough for the prompt to come back first.
	{
		sleep 2
		printf "cd /beta/tmp\n"; sleep 2
		printf "sleep 30\n"; sleep 2
		printf "\003"; sleep 3
		printf "echo after\n"; sleep 2
		printf "cat\n"; sleep 1
		printf "\004"; sleep 3
		printf "echo again\n"; sleep 2
		printf "exit\n"; sleep 2
	} | timeout 180 docker exec -i -u mesh -e HOME=/home/mesh -e TERM=xterm \
		"$node1" script -qec "/bssh /home.net" /dev/null > /tmp/row-8.3-out 2>&1 || :
	sed "s/\r//g" /tmp/row-8.3-out | cat -v > /tmp/row-8.3-clean
	fail() {
		echo "row 8.3: $1" >&2
		cat /tmp/row-8.3-clean >&2; exit 1
	}
	# Ctrl-C ended sleep and the shell ran the next command.
	grep -q "^after$" /tmp/row-8.3-clean || fail "Ctrl-C did not end sleep, or ended bssh"
	# Ctrl-D ended cat and the shell ran the next command.
	grep -q "^again$" /tmp/row-8.3-clean || fail "Ctrl-D did not end cat, or ended bssh"
	# The shell stayed open across the interrupts and exit ended it.
	if [ "$(grep -c "beta:/beta/tmp" /tmp/row-8.3-clean)" -lt 4 ]; then
		fail "the shell did not stay open across the interrupts"
	fi
'
echo "PASS row 8.3: Ctrl-C and Ctrl-D reached the command, not bssh, and the session stayed open"
