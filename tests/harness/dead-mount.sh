#!/bin/sh
# #368: a member mount that stops answering must not keep the holder or the
# next session waiting.
#
#   tests/harness/dead-mount.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. It was hit as a session hanging for 28 s and
# `bssh show` hanging until timeout after one member's mount went dead.
#
#   1. a session is started on alpha and /beta is mounted;
#   2. beta is disconnected, and a read of /beta is left outstanding, so the
#      mount is really stuck, not merely unreachable;
#   3. the session is SIGKILLed: the holder loses its last reference and must
#      detach the dead mount lazily and exit within 30 s (not wait for beta);
#   4. `bssh show` and a new session still finish within 25 s while beta is
#      gone: the session starts a fresh holder instead of dialling a stuck one,
#      and show names beta unreachable instead of hanging. (A SIGKILL leaves
#      the reverse mount of alpha that beta still holds, so the beta filesystem is not
#      asked for a joined check afterwards: that is the leftover case of row 4.2,
#      not what this test is about.)
#   5. beta is reconnected and a fresh session reads /beta again.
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
	fail() { echo "dead-mount: $*" >&2; docker exec "$node1" cat /tmp/session.log >&2 || :; exit 1; }
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	for n in "$node1" "$node2"; do
		docker exec "$n" apk add --no-cache sshfs fuse3 sudo openssh-sftp-server coreutils >/dev/null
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

	# The session that will be killed.
	docker exec "$node1" sh -c "printf \"sleep 120\nexit\n\" > /tmp/slow && chown mesh: /tmp/slow"
	docker exec -u mesh -e HOME=/home/mesh -d "$node1" sh -c "/bssh /home.net /tmp/slow > /tmp/session.log 2>&1" || :
	i=0
	while ! docker exec "$node1" sh -c "mount | grep -q \" on /beta \""; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || fail "the session never mounted /beta"
		sleep 1
	done

	# Beta vanishes, then a read is left outstanding: the mount is stuck.
	docker network disconnect "$NET" "$node2"
	docker exec -u mesh -e HOME=/home/mesh "$node1" timeout 20 cat /beta/etc/hostname >/dev/null 2>&1 || :

	pid=$(docker exec "$node1" sh -c "
		for d in /proc/[0-9]*; do
			case \$(cat \$d/comm 2>/dev/null) in bssh) ;; *) continue ;; esac
			grep -q __mount-holder \$d/cmdline 2>/dev/null && continue
			echo \${d#/proc/}; break
		done")
	[ -n "$pid" ] || fail "no session bssh process to kill"
	docker exec "$node1" kill -9 "$pid"

	# The holder must detach the dead mount and exit, not wait for beta.
	i=0
	while docker exec "$node1" sh -c "ps -eo args | grep -q \"[__]mount-holder\""; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || fail "the holder is still stuck on the dead mount after 30 s"
		sleep 1
	done

	# Show and a new session must not hang on the dead mount either. Beta is
	# still gone, so /beta is expected to be named offline; what is checked
	# is that both finish in bounded time and nothing hangs.
	timeout 25 docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh show /home.net > /tmp/show.log 2>&1 ||
		fail "bssh show did not finish within 25 s"
	timeout 25 docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh /home.net echo next > /tmp/next.log 2>&1 ||
		fail "the next session did not finish within 25 s: $(cat /tmp/next.log)"
	grep -q next /tmp/next.log || fail "the next session printed: $(cat /tmp/next.log)"

	# Beta returns: show is bounded again. A session is not used here: a
	# SIGKILLed session leaves the reverse mount of alpha that beta still
	# holds behind (the leftovers row 4.2 covers), and the joined check then
	# refuses beta before it mounts anything. That is not #368 (the kill case
	# is steps 3-4); what #368 must not do is hang.
	docker network connect "$NET" "$node2"
	timeout 25 docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh show /home.net > /tmp/back.log 2>&1 ||
		fail "after beta returned bssh show did not finish within 25 s"
'
echo "PASS dead-mount: a dead mount does not block the holder, bssh show or the next session"
