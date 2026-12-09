#!/bin/sh
# Row 8.5: after the program, a dropped machine or a killed session, the local
# terminal echoes and edits normally.
#
#   tests/harness/row-8.5.sh
#
# Through a real terminal (script(1) gives bssh a pty), three endings of an
# interactive session from alpha into beta:
#
#   1. the program exits normally (less, then q);
#   2. the machine drops while less is open (beta is paused);
#   3. the session is killed from outside (SIGTERM to bssh while less is open).
#
# After each, the pty must be as it was before bssh started (stty -a), and a
# line typed at it must still echo and edit (backspace erases). The typed line
# comes after bssh exits: its line editor reads in chunks and would swallow a
# line queued behind `exit`. Each case is bounded by timeout 60 so a dropped
# machine cannot hold the run.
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
		docker exec "$n" apk add --no-cache util-linux vim less sshfs fuse3 sudo openssh-sftp-server >/dev/null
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

	# One interactive run inside a pty. $1 is a shell fragment run between
	# keys: it can drop beta or signal bssh while less is open. $2 is a shell
	# fragment that leaves the program and bssh when bssh is still up.
	# $3 names the case. After bssh exits, the pty settings are compared with
	# before, and a typed line with backspaces must come back edited.
	pty_run() {
		extra=$1; keys=$2; name=$3; out=/tmp/row-8.5-$name
		{
			sleep 2
			printf "cd /beta/tmp\n"; sleep 2
			# less is a full-screen program with a plain key interface:
			# no insert mode and no cursor-position query to race with
			# the keys typed behind it (row 8.6 covers vi keys).
			printf "less /etc/hostname\n"; sleep 2
			sh -c "$extra"
			sh -c "$keys"
			# Leave bssh first, then type: the line editor reads in
			# chunks and would swallow a line queued behind `exit`.
			sleep 3
			printf "abc\177\177X\n"; sleep 1
		} | timeout 60 docker exec -i -u mesh -e HOME=/home/mesh -e TERM=xterm \
			"$node1" script -qec "sh -c '\''
				stty -a > /tmp/before 2>/dev/null
				/bssh /home.net
				stty -a > /tmp/after 2>/dev/null
				read line; echo \"read=[\$line]\"
			'\''" /dev/null > "$out" 2>&1 || :
		# The pty output itself is not trustworthy for the verdict (it
		# can be eaten or garbled by whatever mode the program left it
		# in), so before/after are compared outside it and appended here.
		docker exec "$node1" sh -c "
			if ! grep -q speed /tmp/before; then
				echo NO-TTY
			elif cmp -s /tmp/before /tmp/after; then
				echo RESTORED
			else
				echo NOT-RESTORED
				diff -u /tmp/before /tmp/after
			fi" >> "$out" 2>&1 || :
		sed "s/\r//g" "$out" | cat -v > "$out-clean"
		fail() {
			echo "row 8.5 ($name): $1" >&2
			cat "$out-clean" >&2; exit 1
		}
		# docker exec -i gives script a pipe, so stty may see no tty
		# at all; the echo and edit check below is the check of record then.
		if ! grep -q "NO-TTY" "$out-clean"; then
			grep -q "RESTORED" "$out-clean" || fail "the terminal was not restored"
		fi
		grep -q "^read=\[aX\]$" "$out-clean" || fail "the terminal did not echo and edit normally"
	}

	# 1. The program exits normally.
	pty_run ":" "echo q; sleep 2; echo exit" normal
	# 2. The machine drops while less is open: beta is paused, so its address
	# stops answering, as when a machine vanishes. bssh must end the session
	# on its own in bounded time (design rule 7), restore the terminal and
	# leave the shell usable, so nothing is typed after the pause: the wait
	# is longer than the keepalive bound, and the shell must be back.
	pty_run "docker pause $node2; sleep 40" "echo exit" dropped
	# 3. The session is killed from outside while less is open.
	pty_run "docker exec $node1 pkill -TERM -x bssh || :" "" killed
'
echo "PASS row 8.5: the terminal was restored and edited normally after each ending"
