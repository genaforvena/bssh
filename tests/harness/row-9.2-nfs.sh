#!/bin/sh
# Row 9.2, the NFS half: two sessions at once with the NFS member.
#
#   tests/harness/row-9.2-nfs.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. beta reports Darwin (a stand-in `uname -s`, as row
# 6.0a), so alpha is served to it over NFS through the SSH tunnel instead of
# sshfs.
#
# Two bssh sessions run at once on alpha. The NFS reverse mount is owned by a
# holder shared by both, like the sshfs side: macOS's NFS server grants one
# mount only, so a second session must reuse the first's mount instead of
# asking for another. A userspace NFS client on beta (the stand-in for macOS's
# mount_nfs) mounts it once, refuses a second mount with macOS's EPERM line,
# reads a marker through it and keeps re-reading every second, so "still
# usable" is an observed read.
#
# Phase 1: A and B run, one mount. Ending A normally must leave B reading.
#   Killing B with SIGKILL then stops the mount, and nothing is left.
# Phase 2: C and D run. Killing D with SIGKILL must leave C reading.
#   Ending C leaves nothing mounted or listening.
set -eu
BSSH_DOCKER_ARGS="--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined"
export BSSH_DOCKER_ARGS
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN
(cd "$root" && CGO_ENABLED=0 go build -o "$root/nfsclient" ./tests/harness/nfsclient)
NFSCLIENT=$root/nfsclient
export NFSCLIENT root

"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$NFSCLIENT" "$node1:/nfsclient"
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

	# beta stands in for macOS: uname says Darwin, and mount_nfs runs the
	# userspace client on the forwarded port instead of a kernel mount.
	# Each mount keeps its own results file, named after its mount point,
	# and umount stops only the client of its own point (the row-6.0a
	# stand-ins stop every client, which would hide a shared-server bug).
	docker exec "$node2" sh -c "mkdir -p /usr/local/bin /tmp/row92; chmod 777 /tmp/row92"
	docker cp "$root/tests/harness/row-6.0a/uname" "$node2:/usr/local/bin/uname"
	docker exec "$node2" chmod +x /usr/local/bin/uname
	# beta also needs sshfs (the stand-in only covers mount_nfs), because
	# the forward mount of beta is sshfs whenever beta is taken as Linux;
	# Darwin only changes how alpha is served to beta.
	docker exec "$node2" sh -c "cat > /usr/local/bin/mount_nfs <<\"EOF\"
#!/bin/sh
port= point= prev=
for a in \"\$@\"; do
	case \$prev in -o)
		oldifs=\$IFS; IFS=,
		for opt in \$a; do case \$opt in port=*) port=\${opt#port=} ;; esac; done
		IFS=\$oldifs ;;
	esac
	case \$a in 127.0.0.1:/|127.0.0.1:/*) ;; -*) ;; *) point=\$a ;; esac
	prev=\$a
done
[ -n \"\$port\" ] || { echo mount_nfs: no port >&2; exit 1; }
[ -n \"\$point\" ] || { echo mount_nfs: no point >&2; exit 1; }
dir=/tmp/row92/\$(basename \"\$point\")
mkdir -p \"\$dir\"
# A real mount at the point, so the bssh check of the member mount
# listing (remotelyMounted) finds it, as it would find the macOS NFS mount.
# The point belongs to root (join made it), hence sudo. One mount
# per server, as the NFS server on macOS does: a second mount_nfs of
# the same point gets EPERM, with its own words. The lock is held by the
# client process, so it is free again when the client exits.
exec 9>\"\$dir/mount.lock\"
if ! flock -n 9; then
	printf \"mount_nfs: can\\047t mount / from 127.0.0.1 onto %s: Operation not permitted\\n\" \"\$point\" >&2
	exit 1
fi
sudo -n mount -t tmpfs tmpfs \"\$point\" || exit 1
# A real mount_nfs returns once the mount is up; the client keeps serving it
# in the background. Run in the foreground, the script never reached its
# bssh-mounted line, the holder start timed out after 10 s and died, and the
# ref count never reached 2: the client went away with A.
# stdin is detached: the ssh running this script keeps the tunnel, and
# the channel end must not read as the mount being closed. The lock on fd 9
# is inherited, so it stays held until the client exits.
/nfsclient -port \"\$port\" -point \"\$point\" -results \"\$dir/results\" -watch < /dev/zero > \"\$dir/client.log\" 2>&1 &
EOF
cat > /usr/local/bin/umount <<\"EOF\"
#!/bin/sh
for p in /proc/[0-9]*; do
	pid=\${p#/proc/}
	cmd=\$(tr \"\\\\0\" \" \" < \"\$p/cmdline\" 2>/dev/null) || continue
	case \$cmd in */nfsclient*\"-point \$1 \"*) kill -TERM \"\$pid\" ;; esac
done
# The client ends the mount when it is signalled; wait for it to go.
i=0
while [ \"\$i\" -lt 10 ] && grep -q \" \$1 \" /proc/self/mounts; do
	i=\$((i + 1)); sleep 1
done
sudo -n umount \"\$1\" 2>/dev/null || :
EOF
chmod +x /usr/local/bin/mount_nfs /usr/local/bin/umount"
	docker cp "$NFSCLIENT" "$node2:/nfsclient"

	# The marker each client reads through its mount, on alpha.
	docker exec "$node1" sh -c "printf marker > /tmp/row6-marker; chmod 644 /tmp/row6-marker"

	# start NAME: launch a bssh session on alpha in the background that just
	# waits, so its NFS mount stays up until it is ended or killed.
	start() {
		docker exec "$node1" sh -c "printf \"#!/bin/sh\nsleep 300\n\" > /tmp/s-$1; chmod 755 /tmp/s-$1"
		docker exec -u mesh -e HOME=/home/mesh -d "$node1" /bssh /home.net "/tmp/s-$1" \
			> "/tmp/session-nfs-$1.log" 2>&1 || :
	}
	# session_pid NAME: the bssh process of session NAME (each session runs
	# its own script, /tmp/s-NAME, so the command line tells them apart).
	session_pid() {
		docker exec "$node1" sh -c "for p in \$(pidof bssh); do
			tr \"\\0\" \" \" < /proc/\$p/cmdline | grep -q \"/tmp/s-$1\" && echo \$p
		done" 2>/dev/null | head -1
	}
	# Both sessions mount alpha at the same point on beta (/alpha), and the
	# NFS server grants one mount only (as macOS does), so there must be
	# exactly one client serving it, shared by both sessions: its reads keep
	# going while either session is up.
	reads() {
		docker exec "$node2" sh -c "cat /tmp/row92/*/results 2>/dev/null | grep -c \"^read ok\" || echo 0" | head -1
	}
	clients() {
		docker exec "$node2" sh -c "pidof nfsclient | wc -w" | head -1
	}
	# refused: fail if any session log shows a mount_nfs that was refused,
	# the failure macOS shows for a second mount of the same server (the
	# holder log is inside the container, not here).
	refused() {
		bad=$(cat /tmp/session-nfs-*.log 2>/dev/null | grep -F "mount / from 127.0.0.1" || :)
		[ -z "$bad" ] || { echo "row 9.2 nfs: a mount was refused: $bad" >&2; exit 1; }
	}
	# wait_for WHAT COUNT CMD: CMD prints a number; wait until it is COUNT or more.
	wait_for() {
		i=0
		while [ "$($3)" -lt "$2" ]; do
			i=$((i + 1))
			[ "$i" -lt 60 ] || {
				docker exec "$node2" sh -c "cat /tmp/row92/*/results 2>/dev/null || :" >&2
				cat /tmp/session-nfs-*.log >&2 || :
				echo "row 9.2 nfs: $1 is $($3), want $2" >&2
				exit 1
			}
			sleep 1
		done
	}
	# no_mounts: no client on beta is still serving a mount.
	no_mounts() {
		i=0
		while docker exec "$node2" sh -c "pidof nfsclient >/dev/null"; do
			i=$((i + 1))
			[ "$i" -lt 30 ] || { echo "row 9.2 nfs: a client is still mounted" >&2; exit 1; }
			sleep 1
		done
	}

	start A; start B
	i=0
	while [ -z "$(session_pid A)" ] || [ -z "$(session_pid B)" ]; do
		i=$((i + 1))
		[ "$i" -lt 60 ] || { echo "row 9.2 nfs: the two sessions did not start" >&2; exit 1; }
		sleep 1
	done
	wait_for "one client" 1 clients
	wait_for "reads with both sessions" 4 reads
	refused

	# Ending A normally leaves the shared mount of B up: the client and the
	# reads keep going.
	docker exec "$node1" kill -TERM "$(session_pid A)"
	i=0
	while [ -n "$(session_pid A)" ]; do
		i=$((i + 1))
		[ "$i" -lt 30 ] || { echo "row 9.2 nfs: session A did not end" >&2; exit 1; }
		sleep 1
	done
	[ "$(clients)" -eq 1 ] || { echo "row 9.2 nfs: the client went away with A, while B still runs" >&2; exit 1; }
	before=$(reads)
	sleep 3
	[ "$(reads)" -gt "$before" ] || {
		echo "row 9.2 nfs: reading stopped after A ended ($before reads)" >&2
		docker exec "$node2" sh -c "cat /tmp/row92/*/results 2>/dev/null || :" >&2
		echo "--- holder state on alpha:" >&2
		docker exec "$node1" sh -c "for f in /tmp/bssh-mounts-*/*.state; do echo \"\$f: \$(cat \"\$f\")\"; done" >&2 || :
		echo "--- processes on alpha:" >&2
		docker exec "$node1" sh -c "ps -eo pid,ppid,args | grep -e bssh -e mount -e ssh | grep -v grep" >&2 || :
		echo "--- processes on beta:" >&2
		docker exec "$node2" sh -c "ps -eo pid,ppid,args | grep -e nfsclient -e mount -e ssh | grep -v grep" >&2 || :
		exit 1
	}

	# Killing B with SIGKILL drops the last reference: the mount goes.
	docker exec "$node1" kill -KILL "$(session_pid B)"
	no_mounts

	# Phase 2: killing D leaves the shared mount of C reading; ending C leaves
	# nothing.
	start C; start D
	i=0
	while [ -z "$(session_pid C)" ] || [ -z "$(session_pid D)" ]; do
		i=$((i + 1))
		[ "$i" -lt 60 ] || { echo "row 9.2 nfs: the second pair did not start" >&2; exit 1; }
		sleep 1
	done
	wait_for "one client again" 1 clients
	wait_for "reads with C and D" 4 reads
	refused
	docker exec "$node1" kill -KILL "$(session_pid D)"
	sleep 1
	[ "$(clients)" -eq 1 ] || { echo "row 9.2 nfs: the client went away with D, while C still runs" >&2; exit 1; }
	before=$(reads)
	sleep 3
	[ "$(reads)" -gt "$before" ] || {
		echo "row 9.2 nfs: reading stopped after D was killed ($before reads)" >&2
		exit 1
	}
	docker exec "$node1" kill -TERM "$(session_pid C)"
	no_mounts
'
echo "PASS row 9.2 nfs: ending one session left the other reading; killing one left the other reading; after the last nothing was mounted"
