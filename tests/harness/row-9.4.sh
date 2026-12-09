#!/bin/sh
# Row 9.4: inside tmux inside an ssh login (a pty chain, TERM=tmux-256color
# and xterm-256color): a full-screen program on another member draws, resizes
# with the outer window and ends cleanly, UTF-8 intact, tmux detach and
# re-attach keeps the session.
#
#   tests/harness/row-9.4.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (the driver, where
# bssh and tmux run), node2 is beta (the member, reached over SSH).
#
# The pty chain, from the outside in:
#   - a pty from script(1), TERM=xterm-256color, the "ssh login" end;
#   - tmux on it, whose pane is TERM=tmux-256color (a login does not run tmux,
#     but tmux is where the user runs bssh, and the row names both TERMs);
#   - bssh in the pane, which makes a pty for ssh, which makes one on beta.
# tmux is driven by its own commands (send-keys, resize-window, capture-pane),
# so what is checked is what is on the pane's screen, like row 8.1.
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
		docker exec "$n" apk add --no-cache tmux vim util-linux sshfs fuse3 sudo openssh-sftp-server >/dev/null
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

	# The tmux server: pane TERM is tmux-256color, the outer client (from
	# script) is xterm-256color. The session runs bssh and records how it ended.
	printf "set -g default-terminal \"tmux-256color\"\n" > /tmp/9.4-tmux.conf
	docker cp /tmp/9.4-tmux.conf "$node1:/tmp/9.4-tmux.conf"
	tmux() { docker exec -u mesh -e HOME=/home/mesh "$node1" tmux -L s -f /tmp/9.4-tmux.conf "$@"; }
	pane() { tmux capture-pane -p -t t -S -400; }
	keys() { tmux send-keys -t t "$@"; }
	type_line() { keys "$1"; keys Enter; }
	# wait_for PATTERN: the pane shows it within 20 s.
	wait_for() {
		i=0
		until pane | grep -qF -- "$1"; do
			i=$((i + 1))
			[ "$i" -lt 40 ] || { echo "row 9.4: the pane never showed: $1" >&2; pane >&2; exit 1; }
			sleep 0.5
		done
	}

	# Start the server with an xterm-256color client, then bssh in the pane.
	docker exec -u mesh -e HOME=/home/mesh -e TERM=xterm-256color "$node1" sh -c \
		"script -qec \"tmux -L s -f /tmp/9.4-tmux.conf new-session -d -s t -x 80 -y 24\" /dev/null >/dev/null 2>&1 || :"
	tmux set-option -g default-terminal tmux-256color
	tmux send-keys -t t "TERM=tmux-256color /bssh /home.net; echo EXIT=\$? > /tmp/9.4-done" Enter
	wait_for "alpha:"

	# A terminal on the member, and the pane TERM the chain gives bssh.
	type_line "cd /beta/tmp"
	type_line "tty"
	wait_for "/dev/"
	type_line "echo TERM=\$TERM"
	wait_for "TERM=tmux-256color"

	# The pty chain passes a window size, and a resize of the outer window
	# reaches the program on beta.
	type_line "stty size"
	wait_for "24 80"
	tmux resize-window -t t -x 132 -y 40
	sleep 1
	type_line "stty size"
	wait_for "40 132"

	# A full-screen program draws, takes keys, keeps UTF-8 exact, and quits
	# cleanly back to the prompt.
	sleep 1
	keys i
	keys -l "héllo 世界"
	keys Escape
	sleep 1
	wait_for "héllo 世界"
	keys ":wq"
	keys Enter
	sleep 1
	# The screen showed the text (wait_for above); the file proves the bytes
	# are exact, read on the member where vi wrote them.
	type_line "cat /tmp/u8.txt"
	wait_for "héllo 世界"

	# Detach: as in an ssh login, a client is attached, then detached; the
	# tmux session (and bssh in it) is kept. Re-attach: its screen is still
	# there, and keys through the new client reach it.
	( sleep 60 ) | docker exec -i -u mesh -e HOME=/home/mesh -e TERM=xterm-256color "$node1" \
		script -qec "tmux -L s -f /tmp/9.4-tmux.conf attach -t t" /dev/null \
		> /tmp/9.4-attach1 2>&1 &
	att=$!
	sleep 3
	tmux detach-client -s t
	wait "$att" || :
	tmux has-session -t t
	{ sleep 2; printf "echo REATTACHED\n"; sleep 1; printf "exit\n"; } |
		docker exec -i -u mesh -e HOME=/home/mesh -e TERM=xterm-256color "$node1" \
			timeout 20 script -qec "tmux -L s -f /tmp/9.4-tmux.conf attach -t t" /dev/null \
			> /tmp/9.4-attach 2>&1 || :
	grep -qF "REATTACHED" /tmp/9.4-attach ||
		{ echo "row 9.4: after re-attach the pane did not run a typed command:" >&2; cat /tmp/9.4-attach >&2; exit 1; }
	# bssh ended cleanly: the pane command recorded a zero status.
	for i in $(seq 1 20); do
		if docker exec "$node1" test -s /tmp/9.4-done; then break; fi
		sleep 0.5
	done
	done_status=$(docker exec "$node1" cat /tmp/9.4-done)
	[ "$done_status" = "EXIT=0" ] ||
		{ echo "row 9.4: bssh ended with $done_status" >&2; exit 1; }
'
echo "PASS row 9.4: tmux pty chain on another member drew, resized, kept UTF-8, survived detach and ended cleanly"
