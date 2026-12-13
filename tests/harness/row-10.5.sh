#!/bin/sh
# Row 10.5: a light member is slow or stalls: a listing or read gives up within
# 30 s with a clear error and does not hang the session or other members.
#
#   tests/harness/row-10.5.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs) and node2 is beta, written in the network file as `beta HOST light`.
# Beta answers a connection (so it is not offline), but its shell stalls: the
# key it accepts runs a forced command that answers `true` and sleeps for ten
# minutes on anything else. A listing or read of /beta therefore waits on a
# member that never answers it, which is what the row is about.
#
# Checks, in a session on alpha:
#   - `ls /beta` exits non-zero within 30 s of starting (measured, with slack
#     for the session's start), and its error names beta;
#   - the session is not hung: a later command in the same session line runs
#     (`echo after`), and reading alpha still works;
#   - the whole session ends by itself, well within the outer timeout, so the
#     stall did not hang bssh.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN
# The session mounts with FUSE, so the nodes need the device and capability
# AGENTS.md names for it.
BSSH_DOCKER_ARGS="--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined"
export BSSH_DOCKER_ARGS

"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s light\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	# The mount point of the light member on the driver, as bssh join makes it.
	docker exec "$node1" sh -c "mkdir -p /beta && chown mesh: /beta"
	docker cp "$net" "$node1:/home.net"
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo >/dev/null
	done
	# Beta accepts the key, but answers only `true` and hangs, silent, on
	# every other command: a member that never answers, not one that answers
	# slowly (a sleeping shell still writes the ssh banner and holds the
	# connection open, which hid the real bound behind ssh liveness).
	key=$(docker exec "$node2" cat /home/mesh/.ssh/authorized_keys)
	docker exec "$node2" sh -c "printf \"command=\\\"/bin/sh -c \\\\\\\"if [ \\\\\\\$SSH_ORIGINAL_COMMAND = true ]; then exit 0; fi; exec sleep 600\\\\\\\"\\\",no-pty,no-port-forwarding $key\n\" > /home/mesh/.ssh/authorized_keys"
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

	# A session on alpha that lists the stalled member, then keeps going.
	# The kernel shows only "I/O error", so the member name and the stall
	# must be in the holder log; it is deleted when the session ends, so the
	# command reads it while the mount is still up. stderr is merged into
	# stdout inside the session: docker demuxes the two streams and can glue a
	# later line onto an unterminated stderr line (`afterls: ...`), which is
	# not what a user sees on one terminal.
	alpha=$(docker exec "$node1" hostname)
	start=$(date +%s)
	set +e
	docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb \
		"$node1" timeout 90 /bssh /home.net "exec 2>&1; ls /beta; echo after; cat /etc/hostname; cat /tmp/bssh-mounts-\$(id -u)/beta.log" \
		</dev/null > /tmp/10.5.log 2>&1
	status=$?
	set -e
	elapsed=$(( $(date +%s) - start ))
	cat /tmp/10.5.log
	[ "$status" -ne 124 ] || { echo "row 10.5: bssh hung on a stalled light member (90 s)" >&2; exit 1; }
	[ "$elapsed" -lt 40 ] || { echo "row 10.5: the stalled listing was not given up on in 30 s: took ${elapsed}s" >&2; exit 1; }
	grep -q "beta: /: beta: no answer" /tmp/10.5.log || { echo "row 10.5: the error does not name beta and the stall" >&2; exit 1; }
	grep -qx after /tmp/10.5.log || { echo "row 10.5: the session did not continue after the stalled listing" >&2; exit 1; }
	grep -qx "$alpha" /tmp/10.5.log || { echo "row 10.5: alpha could not be read after the stall" >&2; exit 1; }
'
echo "PASS row 10.5: a stalled light member gives up within 30 s with an error naming it, and the session goes on"
