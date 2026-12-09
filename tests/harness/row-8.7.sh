#!/bin/sh
# Row 8.7: a member without the terminal type of the user (an old system,
# TERM=tmux-256color) still runs the program.
#
#   tests/harness/row-8.7.sh
#
# Two containers: alpha is the driver (local), beta a member reached over
# SSH. beta does not know tmux-256color (its terminfo is removed), the user's
# TERM. Through a real terminal (script(1) gives bssh a pty), the shell enters
# beta's tree and runs vi there: bssh must give beta a terminal type it does
# know, so vi draws, takes keys and returns to the shell instead of failing
# with an unknown-terminal error.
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
	# beta has no tmux-256color entry: it is an old system that does not know
	# the user terminal type.
	docker exec "$node2" sh -c "rm -f /usr/share/terminfo/*/tmux-256color /etc/terminfo/*/tmux-256color /lib/terminfo/*/tmux-256color 2>/dev/null; if infocmp tmux-256color >/dev/null 2>&1; then echo beta still knows tmux-256color >&2; exit 1; fi"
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

	{
		sleep 2
		printf "cd /beta/tmp\n"; sleep 2
		printf "vi /tmp/x\n"; sleep 2
		printf "ihello\033"; sleep 1
		printf ":q!\n"; sleep 2
		printf "exit\n"; sleep 1
	} | docker exec -i -u mesh -e HOME=/home/mesh -e TERM=tmux-256color \
		"$node1" script -qec "/bssh /home.net" /dev/null > /tmp/row-8.7-out 2>&1 || :
	sed "s/\r//g" /tmp/row-8.7-out | cat -v > /tmp/row-8.7-clean
	fail() {
		echo "row 8.7: $1" >&2
		cat /tmp/row-8.7-clean >&2; exit 1
	}
	grep -q "beta:/beta/tmp" /tmp/row-8.7-clean || fail "the shell did not enter beta"
	# vi drew the inserted text: the editor ran on a member that does not
	# know the user terminal type.
	grep -q "hello" /tmp/row-8.7-clean || fail "the editor did not draw on the old member"
	# No unknown-terminal error.
	if grep -qi "unknown terminal\|terminal type.*unknown\|not a terminal" /tmp/row-8.7-clean; then
		fail "the member rejected the terminal type"
	fi
	# Back at the prompt after :q!.
	[ "$(grep -c "beta:/beta/tmp" /tmp/row-8.7-clean)" -ge 2 ] || fail "the shell did not return after the editor quit"
'
echo "PASS row 8.7: an old member ran the program with a terminal type it knows"
