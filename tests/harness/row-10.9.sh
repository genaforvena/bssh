#!/bin/sh
# Row 10.9: a directory listing of a light member is one round trip: one
# command per directory, and the same directory once per session.
#
#   tests/harness/row-10.9.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs) and node2 is beta, written in the network file as `beta HOST light`.
# Beta's login shell logs every command it is asked to run, so the number of
# commands a listing costs is counted on the member itself, not timed (a
# container's latency is not a router's).
#
# Checks, in a session on alpha:
#   - `/bin/ls /beta/srv/many` lists all 120 names;
#   - two listings of the same directory ran exactly one listing command on
#     the member (one round trip, cached for the session), not one command
#     per name.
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
	tmp=$(mktemp -d)
	net=$tmp/home.net
	printf "alpha local\nbeta %s light\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	docker exec "$node1" apk add --no-cache sshfs fuse3 sudo >/dev/null
	# As bssh join leaves the driver: /beta is a mount point, and /alpha is a
	# directory of links to / so a bare name finds the driver programs.
	docker exec "$node1" sh -c "mkdir -p /beta /alpha && chown mesh: /beta &&
		for e in /[!a]*; do ln -sfn \$e /alpha/\$(basename \$e); done"
	# Beta: 120 names, and a login shell that logs each command it runs and
	# then runs it as a plain sh would.
	mkdir "$tmp/many"
	i=0
	while [ "$i" -lt 120 ]; do
		i=$((i + 1))
		: > "$tmp/many/f$i"
	done
	docker cp "$tmp/many" "$node2:/srv-many"
	docker exec "$node2" sh -c "mkdir -p /srv && mv /srv-many /srv/many"
	# A file that never answers a read (a fifo) must not stall or poison the
	# member: a listing may not open a name to learn its size.
	docker exec "$node2" sh -c "mkdir -p /srv/fifo && mkfifo /srv/fifo/pipe && printf hello > /srv/fifo/other && chown -R mesh: /srv/fifo"
	printf "#!/bin/sh\necho \"\$*\" >> /tmp/cmds\nexec /bin/sh \"\$@\"\n" > "$tmp/logsh"
	docker cp "$tmp/logsh" "$node2:/usr/local/bin/logsh"
	docker exec "$node2" sh -c "
		chmod 755 /usr/local/bin/logsh
		: > /tmp/cmds
		chown mesh: /tmp/cmds
		sed -i \"s|^mesh:.*|mesh:x:1000:1000:mesh:/home/mesh:/usr/local/bin/logsh|\" /etc/passwd"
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

	docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb \
		"$node1" timeout 90 /bssh /home.net "/bin/ls /beta/srv/many | wc -l; /bin/ls /beta/srv/many > /dev/null; timeout 20 /bin/ls /beta/srv/fifo > /dev/null || echo fifo-listing-stalled; /bin/cat /beta/srv/fifo/other" \
		</dev/null > "$tmp/out" 2>&1 || echo "bssh exited $?"
	cat "$tmp/out"
	docker cp "$node2:/tmp/cmds" "$tmp/cmds"
	echo "commands on beta:"
	cat "$tmp/cmds"
	grep -qx 120 "$tmp/out" || { echo "row 10.9: the listing did not return all 120 names" >&2; exit 1; }
	# The one listing command for the directory, sent once for two listings.
	lists=$(grep -c "cd .*srv/many.*for n in" "$tmp/cmds" || :)
	[ "$lists" = 1 ] || { echo "row 10.9: two listings of 120 names ran $lists listing commands on the member, want 1" >&2; exit 1; }
	# No per-name round trip after the listing: the command count stays
	# small (the listing, the walks to /bin, /srv and /beta themselves), not
	# 120 stats.
	cmds=$(wc -l < "$tmp/cmds")
	[ "$cmds" -lt 20 ] || { echo "row 10.9: $cmds commands on the member for 120 names, want a handful" >&2; exit 1; }
	! grep -q fifo-listing-stalled "$tmp/out" || { echo "row 10.9: listing a directory with a fifo stalled" >&2; exit 1; }
	grep -qx hello "$tmp/out" || { echo "row 10.9: after listing a fifo directory the member no longer reads: $(cat "$tmp/out")" >&2; exit 1; }
'
echo "PASS row 10.9: a light member listing is one round trip per directory, cached for the session"
