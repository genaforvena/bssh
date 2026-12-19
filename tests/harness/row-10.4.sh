#!/bin/sh
# Row 10.4: `BSSH_SKIP=a,b` leaves those members out of a session and out of
# join, with one line saying so; an unknown name in the list is reported.
#
#   tests/harness/row-10.4.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. Both are joined. Then, with BSSH_SKIP:
#
#   - BSSH_SKIP=beta in a session: silent until touched, then one line in the
#     failing command; /beta is not mounted, and the session still works;
#   - BSSH_SKIP=beta,gamma: gamma is unknown and is named as such (beta is
#     still skipped, so the list is read name by name, not all or nothing);
#   - an odd list (" beta, beta ,,alpha,, "): spaces trimmed, each name once;
#   - without the variable the same session reaches beta, so the skip is what
#     left it out.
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
	join() {
		docker exec -u mesh -e HOME=/home/mesh "$@" "$node1" /bssh join --sudo /home.net </dev/null
	}
	join
	docker exec "$node2" test -d /alpha || { echo "row 10.4: join did not link alpha on beta" >&2; exit 1; }

	# run: run one session command on alpha under a timeout; sets status
	# and leaves the output in LOG. SKIP is the BSSH_SKIP value (empty: the
	# variable is not set at all).
	run() {
		log=$1; skip=$2; cmd=$3
		set +e
		if [ -n "$skip" ]; then
			docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb -e BSSH_SKIP="$skip" \
				"$node1" timeout 60 /bssh /home.net "$cmd" </dev/null > "$log" 2>&1
		else
			docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb \
				"$node1" timeout 60 /bssh /home.net "$cmd" </dev/null > "$log" 2>&1
		fi
		status=$?
		set -e
		cat "$log"
		[ "$status" -ne 124 ] || { echo "row 10.4: bssh hung past 60 s" >&2; exit 1; }
	}

	# Skipped in a session: silent until touched (#434), /beta is not there,
	# alpha works. /alpha on alpha is a link to /, so its hostname is the
	# container own, which is checked against what the shell says there.
	alpha=$(docker exec "$node1" hostname)
	run /tmp/10.4-skip.log beta "cat /alpha/etc/hostname; test ! -e /beta && echo no-beta"
	[ "$status" -eq 0 ] || { echo "row 10.4: the skipped session exited $status" >&2; exit 1; }
	grep -qx "$alpha" /tmp/10.4-skip.log || { echo "row 10.4: the session did not run on alpha" >&2; exit 1; }
	grep -q no-beta /tmp/10.4-skip.log || { echo "row 10.4: /beta is present although beta was skipped" >&2; exit 1; }
	[ "$(grep -c "^bssh:.*beta" /tmp/10.4-skip.log)" -eq 0 ] ||
		{ echo "row 10.4: a command that never touches beta was told about it" >&2; exit 1; }

	# Touched: named once, in the failing line, and the command fails.
	run /tmp/10.4-touch.log beta "cat /beta/etc/hostname"
	[ "$status" -ne 0 ] || { echo "row 10.4: touching skipped beta did not fail" >&2; exit 1; }
	[ "$(grep -c "beta is offline" /tmp/10.4-touch.log)" -eq 1 ] ||
		{ echo "row 10.4: touching skipped beta did not name it exactly once" >&2; exit 1; }
	grep -q "^bssh: cat: beta is offline" /tmp/10.4-touch.log ||
		{ echo "row 10.4: the touch did not name beta in the failing line" >&2; exit 1; }

	# Not skipped: beta is reachable, so /beta exists. This proves the
	# absence above comes from the variable.
	run /tmp/10.4-noskip.log "" "test -e /beta && echo beta-there"
	[ "$status" -eq 0 ] || { echo "row 10.4: the unskipped session exited $status" >&2; exit 1; }
	grep -q beta-there /tmp/10.4-noskip.log || { echo "row 10.4: /beta is missing without BSSH_SKIP" >&2; exit 1; }

	# Unknown name: gamma is reported once, not once per applySkip (#845),
	# and beta is still skipped.
	run /tmp/10.4-unknown.log beta,gamma "test ! -e /beta && echo no-beta"
	[ "$(grep -c "BSSH_SKIP names gamma" /tmp/10.4-unknown.log)" -eq 1 ] ||
		{ echo "row 10.4: the unknown name gamma is not reported exactly once" >&2; exit 1; }
	grep -q no-beta /tmp/10.4-unknown.log || { echo "row 10.4: beta is not skipped when the list also has an unknown name" >&2; exit 1; }

	# An odd list: spaces around names, a name twice, empty fields, a field
	# that is only a space. Each name is read once, so beta is skipped and
	# named once, not once per spelling (#845 is a repeat, not a spelling).
	run /tmp/10.4-odd.log " beta, beta ,,alpha,, " "test ! -e /beta && echo no-beta"
	[ "$status" -eq 0 ] || { echo "row 10.4: the odd-list session exited $status" >&2; exit 1; }
	grep -q no-beta /tmp/10.4-odd.log || { echo "row 10.4: beta is not skipped when the list has spaces and repeats" >&2; exit 1; }
	[ "$(grep -c "^bssh:" /tmp/10.4-odd.log)" -eq 0 ] ||
		{ echo "row 10.4: an odd list warned although every name is a member:" >&2; cat /tmp/10.4-odd.log >&2; exit 1; }

	# Skipped in join: beta is named as left out and nothing new is created
	# for it. Remove the mount point on beta first so its return would show.
	# The reverse mount of alpha on beta (made by the sessions above) is
	# detached lazily when its sshfs goes, so wait for the point to clear:
	# an rmdir on a still-mounted point fails with "Resource busy" (a CI
	# flake), and a lazy-detached mount can leave the directory busy a
	# while longer, so fall back to a lazy unmount and then rmdir.
	for i in $(seq 1 60); do
		docker exec "$node2" mountpoint -q /alpha || break
		sleep 0.25
	done
	if docker exec "$node2" mountpoint -q /alpha; then
		docker exec "$node2" umount -l /alpha
	fi
	docker exec "$node2" rmdir /alpha
	set +e
	docker exec -u mesh -e HOME=/home/mesh -e BSSH_SKIP=beta "$node1" /bssh join --sudo /home.net \
		</dev/null > /tmp/10.4-join.log 2>&1
	join_status=$?
	set -e
	cat /tmp/10.4-join.log
	grep -q beta /tmp/10.4-join.log || { echo "row 10.4: join did not name the skipped beta" >&2; exit 1; }
	grep -q "beta: already joined" /tmp/10.4-join.log &&
		{ echo "row 10.4: join handled beta although beta was skipped" >&2; exit 1; }
	docker exec "$node2" test ! -e /alpha ||
		{ echo "row 10.4: join created alpha on beta although beta was skipped" >&2; exit 1; }
	[ "$join_status" -eq 0 ] || echo "row 10.4: note: join with only a skipped member exited $join_status"
'
echo "PASS row 10.4: BSSH_SKIP leaves members out of a session and join with one line, and reports an unknown name"
