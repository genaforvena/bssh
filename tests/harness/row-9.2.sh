#!/bin/sh
# Row 9.2: two sessions on one network at the same time.
#
#   tests/harness/row-9.2.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. Each session runs a loop on alpha that reads
# /beta/etc/hostname once a second and appends ok/fail to its own log, so
# "still usable" is an observed read, not a mount table alone.
#
# Phase 1, sessions A and B at once:
#   - both read beta successfully;
#   - ending A normally leaves B usable (B keeps reading ok);
#   - killing B with SIGKILL leaves nothing mounted or running.
# Phase 2, sessions C and D at once:
#   - killing D with SIGKILL while C runs leaves C reading ok and mounted;
#   - ending C leaves no mounts or processes on either node.
#
# The NFS half ("the same with the NFS member") is its own script, which CI
# runs through this one: a two-containers run cannot start inside another.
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
	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	# The loop each session runs: read beta once a second until its stop file.
	# The read comes first so even a session stopped at once has recorded one.
	loop=$(mktemp)
	cat > "$loop" <<'"'"'LOOP'"'"'
#!/bin/sh
name=$1
while :; do
	if cat /beta/etc/hostname >/dev/null 2>&1; then echo ok >> /tmp/log-$name
	else echo fail >> /tmp/log-$name; fi
	[ ! -e /tmp/stop-$name ] || break
	sleep 1
done
LOOP
	docker cp "$loop" "$node1:/tmp/loop"
	rm -f "$loop"
	docker exec "$node1" sh -c "chmod 755 /tmp/loop; chown mesh: /tmp/loop"

	# start NAME: launch session NAME in the background. Its stop file is
	# removed and its log emptied here, so it runs until stop NAME.
	start() {
		docker exec "$node1" sh -c "rm -f /tmp/stop-$1; : > /tmp/log-$1; chown mesh: /tmp/log-$1"
		docker exec -u mesh -e HOME=/home/mesh -d "$node1" /bssh /home.net /tmp/loop "$1" \
			> "/tmp/session-$1.log" 2>&1 || :
	}
	# oks NAME: how many successful reads session NAME has recorded.
	oks() {
		docker exec "$node1" sh -c "grep -c ^ok /tmp/log-$1 2>/dev/null || :" | head -1
	}
	# wait_oks NAME MIN: wait until NAME has at least MIN successful reads.
	wait_oks() {
		i=0
		while [ "$(oks "$1")" -lt "$2" ]; do
			i=$((i + 1))
			[ "$i" -lt 60 ] || {
				docker exec "$node1" cat "/tmp/log-$1" >&2 || :
				cat "/tmp/session-$1.log" >&2 || :
				echo "row 9.2: session $1 never read beta" >&2
				exit 1
			}
			sleep 1
		done
	}
	# session_pid NAME: pid on alpha of the bssh process running /tmp/loop NAME.
	session_pid() {
		docker exec "$node1" sh -c "for p in \$(pidof bssh); do
			tr \"\\0\" \" \" < /proc/\$p/cmdline | grep -q \"/tmp/loop $1\" && echo \$p
		done" 2>/dev/null | head -1
	}
	# stop NAME: end session NAME normally and wait for its process to go.
	stop() {
		docker exec "$node1" touch "/tmp/stop-$1"
		i=0
		while [ -n "$(session_pid "$1")" ]; do
			i=$((i + 1))
			[ "$i" -lt 30 ] || { echo "row 9.2: session $1 did not end" >&2; exit 1; }
			sleep 1
		done
	}
	# mounts NODE: the session mounts visible on NODE.
	mounts() {
		docker exec "$1" sh -c "mount | grep -E \" on /(alpha|beta) \" || :"
	}
	# leftovers WHAT: fail if either node still has a session mount, process
	# or listening socket after WHAT.
	leftovers() {
		bad=
		for n in "$node1" "$node2"; do
			m=$(docker exec "$n" sh -c "
				mount | grep -E \" on /(alpha|beta) \" || :
				ps -eo args | grep -E \"^(/bssh|sshfs|sftp-server)\" | grep -v grep || :")
			[ -z "$m" ] || bad="$bad $n: $m"
		done
		[ -z "$bad" ] || { echo "row 9.2: leftovers after $1:$bad" >&2; exit 1; }
	}

	# Phase 1: A and B at once; A ends normally, then B is killed.
	start A
	wait_oks A 2
	start B
	wait_oks B 2
	[ -n "$(mounts "$node1")" ] || { echo "row 9.2: no mounts on alpha" >&2; exit 1; }
	[ -n "$(mounts "$node2")" ] || { echo "row 9.2: no mounts on beta" >&2; exit 1; }
	stop A
	before=$(oks B)
	sleep 3
	after=$(oks B)
	[ "$after" -gt "$before" ] || {
		echo "row 9.2: after ending A, B stopped reading beta ($before -> $after)" >&2
		leftovers "end A" || :
		exit 1
	}
	pid=$(session_pid B)
	[ -n "$pid" ] || { echo "row 9.2: no B process to kill" >&2; exit 1; }
	docker exec "$node1" kill -9 "$pid"
	sleep 3
	leftovers "kill -9 B"

	# Phase 2: C and D at once; D is killed while C runs.
	start C
	wait_oks C 2
	start D
	wait_oks D 2
	pid=$(session_pid D)
	[ -n "$pid" ] || { echo "row 9.2: no D process to kill" >&2; exit 1; }
	docker exec "$node1" kill -9 "$pid"
	sleep 3
	before=$(oks C)
	sleep 3
	after=$(oks C)
	[ "$after" -gt "$before" ] || {
		echo "row 9.2: after killing D, C stopped reading beta ($before -> $after)" >&2
		exit 1
	}
	[ -n "$(mounts "$node1")" ] || { echo "row 9.2: C lost its mount on alpha after D was killed" >&2; exit 1; }
	stop C
	sleep 1
	leftovers "end C"
'
# row-9.2-nfs.sh uses its own two containers, and CI runs only row-9.2.sh.
"$root/tests/harness/row-9.2-nfs.sh"
echo "PASS row 9.2: two concurrent sessions; ending one kept the other usable, killing one kept the other working, and nothing stayed mounted"
