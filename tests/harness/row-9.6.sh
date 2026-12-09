#!/bin/sh
# Row 9.6: `bssh show NAME` also lists the sessions open on the network now
# (pid, since when, from which terminal).
#
#   tests/harness/row-9.6.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. Three sessions are started on alpha, each with its own
# terminal (script(1) gives every one a pty) running `sleep 300`:
#
#   - with three of them running, `bssh show` must list three sessions, each
#     with a pid that is a live bssh process, a start time and a terminal;
#   - ending one, it lists two and the ended one's pid is gone;
#   - with none running, it lists no session.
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
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo openssh-sftp-server util-linux >/dev/null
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

	# start: run one more session on alpha with its own pty (script(1)),
	# in the background, running sleep 300 so it stays open until killed.
	start() {
		docker exec -d -u mesh -e HOME=/home/mesh "$node1" sh -c \
			"TERM=xterm script -qec \"/bssh /home.net sleep 300\" /dev/null </dev/null >/tmp/session-\$1.log 2>&1"
	}
	# session_pids: pids on alpha of the bssh sessions on /home.net, in start order.
	session_pids() {
		docker exec "$node1" sh -c "for p in \$(pidof bssh 2>/dev/null); do
			tr \"\\0\" \" \" < /proc/\$p/cmdline | grep -q \"/home.net sleep\" && echo \$p
		done" 2>/dev/null | sort -n
	}
	# wait_pids N: wait until N sessions run.
	wait_pids() {
		i=0
		while [ "$(session_pids | wc -l)" -ne "$1" ]; do
			i=$((i + 1))
			[ "$i" -lt 60 ] || {
				docker exec "$node1" sh -c "cat /tmp/session-*.log" >&2 || :
				echo "row 9.6: $1 sessions never ran ($(session_pids | wc -l) did)" >&2
				exit 1
			}
			sleep 1
		done
	}
	# show: run bssh show on alpha and print its output.
	show() {
		docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh show /home.net 2>&1
	}
	# session_lines OUT: how many session lines OUT lists (a line with a pid,
	# a start time and a terminal, not merely the word "session" anywhere).
	session_lines() {
		printf "%s\n" "$1" | grep -cE "^[[:space:]]*(-[[:space:]]*)?session[[:space:]]*:?[[:space:]]*[0-9]+([[:space:]]|,)" || :
	}
	# listed_pids OUT: the session pids OUT really lists, read from the
	# session lines only (not the whole output: a port or container name
	# elsewhere holds the digits of a pid often enough to keep a killed pid
	# looking listed forever).
	listed_pids() {
		printf "%s\n" "$1" | sed -nE "s/^[[:space:]]*(-[[:space:]]*)?session[[:space:]]*:?[[:space:]]*([0-9]+).*/\2/p"
	}

	start A
	wait_pids 1
	start B
	wait_pids 2
	start C
	wait_pids 3

	out=$(show)
	printf "%s\n" "$out"
	[ "$(session_lines "$out")" -eq 3 ] ||
		{ echo "row 9.6: show lists $(session_lines "$out") sessions, want 3" >&2; exit 1; }
	listed=$(listed_pids "$out")
	for p in $(session_pids); do
		printf "%s\n" "$listed" | grep -qx "$p" || { echo "row 9.6: show does not list pid $p" >&2; exit 1; }
	done
	# The terminal is named: a pty path the sessions really run on.
	tty1=$(docker exec -u mesh "$node1" sh -c "readlink /proc/$(session_pids | sed -n 1p)/fd/0" 2>/dev/null) || :
	[ -n "$tty1" ] || { echo "row 9.6: cannot read the terminal of the first session" >&2; exit 1; }
	printf "%s\n" "$out" | grep -q "$tty1" ||
		{ echo "row 9.6: show does not name the terminal $tty1" >&2; exit 1; }

	# End the first session and wait for its process to go. The registry
	# entry is removed as the process exits, so show may still list it for a
	# moment after the pid is gone: wait for show to list only two.
	pidA=$(session_pids | sed -n 1p)
	docker exec "$node1" kill "$pidA"
	wait_pids 2
	i=0
	while :; do
		out=$(show)
		n=$(session_lines "$out")
		if [ "$n" -eq 2 ] && ! listed_pids "$out" | grep -qx "$pidA"; then
			break
		fi
		i=$((i + 1))
		[ "$i" -lt 30 ] || {
			printf "%s\n" "$out" >&2
			echo "row 9.6: after one ended, show lists $n sessions, want 2 without $pidA" >&2
			exit 1
		}
		sleep 1
	done

	for p in $(session_pids); do
		docker exec "$node1" kill "$p"
	done
	wait_pids 0
	i=0
	while :; do
		out=$(show)
		[ "$(session_lines "$out")" -ne 0 ] || break
		i=$((i + 1))
		[ "$i" -lt 30 ] || {
			show >&2
			echo "row 9.6: with no session running, show still lists one after 30 s" >&2
			exit 1
		}
		sleep 1
	done
'
echo "PASS row 9.6: show lists the open sessions with pid, start and terminal, and follows them ending"
