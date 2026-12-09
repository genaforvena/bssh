#!/bin/sh
# Row 6.0a: the NFS file service for members without sshfs (macOS).
#
#   tests/harness/row-6.0a.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta. beta reports Darwin (a stand-in `uname -s`, as row 6.0b
# allows), so bssh serves alpha to it over NFS through the SSH tunnel instead
# of sshfs.
#
# A userspace NFS client (tests/harness/nfsclient, the stand-in for macOS's
# mount_nfs) mounts the port beta's stand-in forward is given, then:
#   - reads /tmp/row6-marker, written on alpha before the session;
#   - creates /tmp/row6-new, chmods it 0600 and renames it;
#   - tries a second mount: it must be refused;
# it then holds the mount until the session ends.
#
# Finally the harness checks that the mount stops with the session: the
# client exits and the server's port is gone.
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
	docker exec "$node2" sh -c "mkdir -p /usr/local/bin /tmp/row6; chmod 777 /tmp/row6"
	for f in uname mount_nfs umount; do
		docker cp "$root/tests/harness/row-6.0a/$f" "$node2:/usr/local/bin/$f"
	done
	docker cp "$NFSCLIENT" "$node2:/nfsclient"
	docker exec "$node2" chmod +x /usr/local/bin/uname /usr/local/bin/mount_nfs /usr/local/bin/umount

	# The marker the client reads, and the session script, on alpha (node1).
	docker exec "$node1" sh -c "printf marker > /tmp/row6-marker; chmod 644 /tmp/row6-marker; printf \"sleep 120\" > /tmp/row6-script; chmod 644 /tmp/row6-script"
	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh /home.net /tmp/row6-script \
		> /tmp/row6-bssh.log 2>&1 &

	# Wait for the client on beta to report, then for the second-mount check.
	i=0
	while :; do
		i=$((i + 1))
		if docker exec "$node2" grep -q "second mount refused" /tmp/row6/results 2>/dev/null; then break; fi
		if docker exec "$node2" grep -qE "^(dial|mount|read|create|chmod|rename|second).*: |was granted" /tmp/row6/results 2>/dev/null; then
			docker exec "$node2" cat /tmp/row6/results >&2
			cat /tmp/row6-bssh.log >&2
			echo "row 6.0a: the NFS client failed" >&2
			exit 1
		fi
		[ "$i" -lt 60 ] || {
			docker exec "$node2" cat /tmp/row6/results >&2 || :
			cat /tmp/row6-bssh.log >&2 || :
			echo "row 6.0a: no result from the NFS client in 60 s" >&2
			exit 1
		}
		sleep 1
	done

	# The real files on alpha: created, chmodded and renamed through NFS.
	docker exec "$node1" sh -c "[ -f /tmp/row6-renamed ] && [ \"\$(stat -c %a /tmp/row6-renamed)\" = 600 ]" || {
		echo "row 6.0a: /tmp/row6-renamed missing or not 0600 on alpha" >&2
		exit 1
	}

	# Ending the session stops the mount: the client gets SIGTERM from the
	# stand-in umount (via nfsMountScript) and says so.
	pid=$(docker exec "$node1" pidof bssh || :)
	pid=${pid%% *}
	[ -n "$pid" ] || { echo "row 6.0a: no bssh process" >&2; exit 1; }
	docker exec "$node1" kill -TERM "$pid"
	i=0
	while :; do
		i=$((i + 1))
		if docker exec "$node2" grep -q "^stopped" /tmp/row6/results 2>/dev/null; then break; fi
		[ "$i" -lt 30 ] || { echo "row 6.0a: the NFS client did not stop with the session" >&2; exit 1; }
		sleep 1
	done
	# Nothing listens on the forwarded port afterwards.
	docker exec "$node2" sh -c "ss -ltn 2>/dev/null | grep -qE \"127.0.0.1:(4[0-9]{4}) \" && exit 1 || exit 0" || {
		echo "row 6.0a: the NFS forward still listens after the session" >&2
		exit 1
	}
'
echo "PASS row 6.0a: the userspace NFS client read, created, chmodded and renamed; a second mount was refused; the mount stopped with the session"
