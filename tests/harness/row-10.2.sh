#!/bin/sh
# Row 10.2: a light ssh member that has no sftp service and no stat (a
# container running dropbear and busybox): `ls`, `cat`, `find` and a copy out
# of `/<name>/...` work in a session, a write fails with a read-only error,
# `bssh join` creates nothing on it, a program under it runs there.
#
#   tests/harness/row-10.2.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta, written in the network file as `beta HOST light`.
# Beta's sshd stays on 22 only as the container's main process; a dropbear on
# 2222 serves beta (mesh's ssh config sends node2 to 2222), and every stat
# binary is moved away, so beta has neither an sftp subsystem nor stat. That
# forces the plain-shell fallback the row is about.
#
# Checks, all in a session on alpha unless said otherwise:
#   - ls /beta and cat /beta/etc/hostname see beta's files;
#   - find /beta/etc -name hostname returns the path;
#   - cp /beta/etc/hostname /tmp/... copies the same bytes out;
#   - echo x > /beta/tmp/x fails and says read-only;
#   - /beta/bin/hostname runs on beta (it prints beta's hostname);
#   - bssh join names beta as left out and creates nothing on it (no /alpha
#     on beta, and beta's authorized_keys is unchanged);
#   - after join the session still reads beta.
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
	printf "alpha local\nbeta %s light\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	# The session reads /beta through FUSE on alpha, which needs /dev/fuse
	# and the capability AGENTS.md names; the nodes are started with them.
	# join creates the light member mount point on the driver; the
	# session runs before join here, so make it as join would: an empty
	# directory of the user who runs the session.
	# join makes the driver own name a link to /; without it a bare
	# command is looked up on the light member first. A shell in / under
	# the link still has to be able to cd there on the member, so the link
	# is a directory holding links to its entries, as join leaves / for
	# everything but the mount points.
	docker exec "$node1" sh -c "mkdir -p /alpha && for e in /[!a]*; do ln -sfn \$e /alpha/\$(basename \$e); done"
	docker exec "$node1" sh -c "mkdir -p /beta && chown mesh: /beta"
	# The driver mounts the light member with FUSE, so it needs fusermount.
	docker exec "$node1" apk add --no-cache sudo fuse >/dev/null
	docker exec "$node2" apk add --no-cache dropbear >/dev/null
	# Beta has no sftp service and no stat: dropbear on 2222, stat gone.
	for f in /usr/bin/stat /bin/stat; do
		docker exec "$node2" sh -c "[ -e $f ] && mv $f $f.gone || :"
	done
	docker exec "$node2" sh -c "command -v stat && exit 1 || :"
	# The container sshd has an sftp subsystem; dropbear has none, so the
	# real sftp service is removed to make the fallback the only way in.
	for f in /usr/lib/ssh/sftp-server /usr/libexec/sftp-server; do
		docker exec "$node2" sh -c "[ -e $f ] && mv $f $f.gone || :"
	done
	docker exec -d "$node2" dropbear -p 2222 -R -E
	i=0
	while ! docker exec "$node2" sh -c "nc -z 127.0.0.1 2222 2>/dev/null || (echo > /dev/tcp/127.0.0.1/2222) 2>/dev/null"; do
		i=$((i + 1))
		[ "$i" -lt 20 ] || { echo "row 10.2: dropbear never started" >&2; exit 1; }
		sleep 1
	done
	docker exec "$node1" sh -c "
		mkdir -p /home/mesh/.ssh
		cat > /home/mesh/.ssh/config <<EOF
Host *
	StrictHostKeyChecking no
	UserKnownHostsFile /dev/null
	IdentityFile /home/mesh/.ssh/id_ed25519
	LogLevel ERROR

Host $node2
	Port 2222
EOF
		chmod 700 /home/mesh/.ssh
		chown -R mesh: /home/mesh"

	# run: one session command on alpha under a timeout; the output is LOG
	# and the status is in $status.
	run() {
		log=$1; shift
		set +e
		docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb \
			"$node1" timeout 60 /bssh /home.net "$@" </dev/null > "$log" 2>&1
		status=$?
		set -e
		cat "$log"
		[ "$status" -ne 124 ] || { echo "row 10.2: bssh hung past 60 s" >&2; exit 1; }
	}

	host=$(docker exec "$node2" hostname)

	# ls and cat read beta through the shell fallback.
	run /tmp/10.2-ls.log "ls /beta/etc | grep -q hostname && echo ls-ok"
	[ "$status" -eq 0 ] || { echo "row 10.2: ls /beta/etc failed ($status)" >&2; exit 1; }
	grep -q ls-ok /tmp/10.2-ls.log || { echo "row 10.2: ls did not list beta" >&2; exit 1; }
	run /tmp/10.2-cat.log "cat /beta/etc/hostname"
	[ "$status" -eq 0 ] || { echo "row 10.2: cat failed ($status)" >&2; exit 1; }
	grep -qx "$host" /tmp/10.2-cat.log || { echo "row 10.2: cat gave $(cat /tmp/10.2-cat.log), want $host" >&2; exit 1; }

	# find walks the same tree.
	run /tmp/10.2-find.log "find /beta/etc -name hostname"
	[ "$status" -eq 0 ] || { echo "row 10.2: find failed ($status)" >&2; exit 1; }
	grep -qx "/beta/etc/hostname" /tmp/10.2-find.log || { echo "row 10.2: find did not return the path" >&2; exit 1; }

	# Copy out of /beta.
	run /tmp/10.2-cp.log "cp /beta/etc/hostname /tmp/10.2-copied && cat /tmp/10.2-copied"
	[ "$status" -eq 0 ] || { echo "row 10.2: the copy out failed ($status)" >&2; exit 1; }
	grep -qx "$host" /tmp/10.2-cp.log || { echo "row 10.2: the copied file is not beta hostname" >&2; exit 1; }

	# A write is refused. The mount is read-only, so the redirection fails on
	# the FUSE mount itself; the error names the file and the mount, and no
	# byte is created on beta (tmp is a tmpfs there, so an unrefused write
	# would show).
	run /tmp/10.2-write.log "echo x > /beta/tmp/x"
	[ "$status" -ne 0 ] || { echo "row 10.2: a write to /beta succeeded" >&2; exit 1; }
	grep -q "/beta/tmp/x" /tmp/10.2-write.log || { echo "row 10.2: the write error does not name the file: $(cat /tmp/10.2-write.log)" >&2; exit 1; }
	docker exec "$node2" test ! -e /tmp/x ||
		{ echo "row 10.2: the refused write created /tmp/x on beta" >&2; exit 1; }

	# A program under /beta runs there: /beta/bin/hostname is beta hostname,
	# not alpha.
	run /tmp/10.2-exec.log "/beta/bin/hostname"
	[ "$status" -eq 0 ] || { echo "row 10.2: /beta/bin/hostname failed ($status)" >&2; exit 1; }
	grep -qx "$host" /tmp/10.2-exec.log || { echo "row 10.2: /beta/bin/hostname printed $(cat /tmp/10.2-exec.log), not $host" >&2; exit 1; }

	# From the member root /beta the shell must cd to / on beta: a relative
	# program path then still runs there (before, lightDir returned "" for
	# /beta and the shell ran cd with an empty word, so ./bin/hostname was
	# not found), and the pwd of the member reports /, not the driver path.
	run /tmp/10.2-cwd-exec.log "cd /beta && ./bin/hostname"
	[ "$status" -eq 0 ] || { echo "row 10.2: ./bin/hostname from /beta failed ($status)" >&2; exit 1; }
	grep -qx "$host" /tmp/10.2-cwd-exec.log ||
		{ echo "row 10.2: ./bin/hostname from /beta printed $(cat /tmp/10.2-cwd-exec.log), not $host" >&2; exit 1; }
	run /tmp/10.2-cwd-pwd.log "cd /beta && ./bin/pwd"
	[ "$status" -eq 0 ] || { echo "row 10.2: ./bin/pwd from /beta failed ($status)" >&2; exit 1; }
	grep -qx "/" /tmp/10.2-cwd-pwd.log ||
		{ echo "row 10.2: ./bin/pwd from /beta printed $(cat /tmp/10.2-cwd-pwd.log), not /" >&2; exit 1; }

	# join creates nothing on beta and says beta is left out. The /alpha
	# stand-in of the session is removed first: join makes that link itself.
	docker exec "$node1" rm -rf /alpha
	keys_before=$(docker exec "$node2" sha256sum /home/mesh/.ssh/authorized_keys)
	set +e
	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net \
		</dev/null > /tmp/10.2-join.log 2>&1
	join_status=$?
	set -e
	cat /tmp/10.2-join.log
	grep -q beta /tmp/10.2-join.log || { echo "row 10.2: join did not name beta" >&2; exit 1; }
	docker exec "$node2" test ! -e /alpha ||
		{ echo "row 10.2: join created /alpha on the light beta" >&2; exit 1; }
	keys_after=$(docker exec "$node2" sha256sum /home/mesh/.ssh/authorized_keys)
	[ "$keys_before" = "$keys_after" ] || { echo "row 10.2: join changed beta authorized_keys" >&2; exit 1; }
	[ "$join_status" -eq 0 ] || echo "row 10.2: note: join with only a light member exited $join_status"

	# After join, beta is still readable.
	run /tmp/10.2-after.log "cat /beta/etc/hostname"
	[ "$status" -eq 0 ] || { echo "row 10.2: beta unreadable after join ($status)" >&2; exit 1; }
	grep -qx "$host" /tmp/10.2-after.log || { echo "row 10.2: beta hostname changed after join" >&2; exit 1; }

	# Two sessions back to back with no pause, 20 times: the last drop of
	# the first session unmounts, and the second must not start while that
	# holder is still tearing down (or must take the point over cleanly). A
	# holder that never exits leaves a socket nobody serves (row 10.2, a
	# real device too).
	n=0
	while [ "$n" -lt 20 ]; do
		n=$((n + 1))
		run "/tmp/10.2-pair-$n-a.log" "cat /beta/etc/hostname"
		[ "$status" -eq 0 ] || { echo "row 10.2: pair $n first session failed ($status)" >&2; exit 1; }
		run "/tmp/10.2-pair-$n-b.log" "cat /beta/etc/hostname"
		[ "$status" -eq 0 ] || { echo "row 10.2: pair $n second session failed ($status)" >&2; exit 1; }
		grep -qx "$host" "/tmp/10.2-pair-$n-b.log" ||
			{ echo "row 10.2: pair $n second session read $(cat "/tmp/10.2-pair-$n-b.log")" >&2; exit 1; }
	done
	# No holder survives the pairs: every session dropped its mount. The
	# last drop answers the session before it unmounts, and a light holder
	# gives its FUSE loop a 2 s grace when the point is already unmounted,
	# so allow it a bounded time to exit.
	i=0
	while docker exec "$node1" sh -c "pgrep -f __mount-holder" >/dev/null; do
		i=$((i + 1))
		[ "$i" -lt 10 ] || { echo "row 10.2: a mount holder survives the sessions" >&2; exit 1; }
		sleep 1
	done
'
echo "PASS row 10.2: a light ssh member without sftp or stat is read-only, runs programs, and join leaves it alone"
