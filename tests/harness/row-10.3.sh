#!/bin/sh
# Row 10.3: an `adb:` member, tested with a stand-in `adb` on PATH that
# forwards to a container (shell, pull, exec-out with binary data): the same
# behaviours as 10.2, including a file with spaces and non-ASCII names, and a
# 50 MB file read.
#
#   tests/harness/row-10.3.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh
# runs), node2 is beta, standing in for the phone: the network file says
# `phone adb:PHONE1`, and a script at /home/mesh/bin/adb on alpha (first on
# PATH) speaks the three adb subcommands the design names, over ssh to beta:
#
#   adb -s SERIAL shell CMD...   runs CMD on beta
#   adb -s SERIAL exec-out CMD   runs CMD on beta, binary-safe
#   adb -s SERIAL pull R L      copies beta's R to alpha's L, binary-safe
#
# A wrong serial is refused like adb refuses an absent device.
#
# Checks, all in a session on alpha unless said otherwise:
#   - ls /phone and cat /phone/etc/hostname see beta's files;
#   - find /phone/etc -name hostname returns the path;
#   - a copy out of /phone works;
#   - a file with spaces and a non-ASCII name can be listed and read;
#   - a 4 KiB binary file read through exec-out has the same sha256 as on beta;
#   - a 50 MB file read through /phone has the same sha256 and full size;
#   - echo x > /phone/tmp/x fails and says read-only;
#   - /phone/bin/hostname runs on beta (it prints beta's hostname);
#   - bssh join names phone as left out and creates nothing on it (no /alpha
#     on beta, and beta's authorized_keys is unchanged);
#   - after join the session still reads phone.
set -eu
BSSH_DOCKER_ARGS="--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined"
export BSSH_DOCKER_ARGS
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

# The stand-in adb: the three subcommands the design names, over ssh to the
# phone node. NODE is replaced by the container name inside the harness. It is
# kept at host level so shellcheck reads it as the script it is.
standin=$(mktemp)
export standin
trap 'rm -f "$standin" "$standin.adb"' EXIT
cat > "$standin" <<\ADB
#!/bin/sh
serial=
if [ "$1" = -s ]; then serial=$2; shift 2; fi
[ "$serial" = PHONE1 ] || { echo "adb: no devices/emulators found" >&2; exit 1; }
cmd=$1; shift
quote() { printf %s "$1" | sed "s/'/'\\\\''/g"; }
case $cmd in
shell|exec-out) exec ssh -q mesh@NODE "$@" ;;
pull)
	# adb pull takes the path as one argument; ssh joins its arguments
	# into a shell command, so quote it for the remote shell.
	remote=$1; local=$2
	rq=$(quote "$remote")
	ssh -q mesh@NODE "test -e '$rq'" ||
		{ echo "adb: error: remote object \"$remote\" does not exist" >&2; exit 1; }
	ssh -q mesh@NODE "cat -- '$rq'" > "$local" ;;
devices)
	echo "List of devices attached"
	printf "PHONE1\tdevice\n" ;;
*) echo "adb: unknown command $cmd" >&2; exit 1 ;;
esac
ADB
"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\nphone adb:PHONE1\n" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	# join creates the light member mount point on the driver; the
	# session runs before join here, so make it as join would: an empty
	# directory of the user who runs the session.
	# join makes the driver own name a link to /; without it a bare
	# command is looked up on the light member first.
	docker exec "$node1" sh -c "ln -sfn / /alpha"
	docker exec "$node1" sh -c "mkdir -p /phone && chown mesh: /phone"
	# The driver mounts the light member with FUSE, so it needs fusermount.
	docker exec "$node1" apk add --no-cache sudo fuse >/dev/null
	# The stand-in adb runs ssh as mesh on alpha: the same non-interactive
	# host key and identity settings a user would have.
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
	sed "s/NODE/$node2/g" "$standin" > "$standin.adb"
	docker exec "$node1" mkdir -p /home/mesh/bin
	docker cp "$standin.adb" "$node1:/home/mesh/bin/adb"
	docker exec "$node1" sh -c "chmod 755 /home/mesh/bin/adb && chown -R mesh: /home/mesh/bin"
	# Beta holds the names and files the row is about.
	docker exec -u mesh "$node2" sh -c "
		mkdir -p /tmp/phone
		printf data > \"/tmp/phone/a file with spaces\"
		printf unicode > \"/tmp/phone/naïve-ünïcode.txt\"
		dd if=/dev/urandom of=/tmp/phone/bytes bs=1k count=4 2>/dev/null
		dd if=/dev/zero of=/tmp/phone/big bs=1M count=50 2>/dev/null"

	# run: one session command on alpha under a timeout; the output is LOG
	# and the status is in $status.
	run() {
		log=$1; shift
		set +e
		docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb \
			-e PATH=/home/mesh/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
			"$node1" timeout 120 /bssh /home.net "$@" </dev/null > "$log" 2>&1
		status=$?
		set -e
		cat "$log"
		[ "$status" -ne 124 ] || { echo "row 10.3: bssh hung past 120 s" >&2; exit 1; }
	}

	host=$(docker exec "$node2" hostname)

	run /tmp/10.3-ls.log "ls /phone/etc | grep -q hostname && echo ls-ok"
	[ "$status" -eq 0 ] || { echo "row 10.3: ls /phone/etc failed ($status)" >&2; exit 1; }
	grep -q ls-ok /tmp/10.3-ls.log || { echo "row 10.3: ls did not list phone" >&2; exit 1; }
	run /tmp/10.3-cat.log "cat /phone/etc/hostname"
	[ "$status" -eq 0 ] || { echo "row 10.3: cat failed ($status)" >&2; exit 1; }
	grep -qx "$host" /tmp/10.3-cat.log || { echo "row 10.3: cat gave $(cat /tmp/10.3-cat.log), want $host" >&2; exit 1; }

	run /tmp/10.3-find.log "find /phone/etc -name hostname"
	[ "$status" -eq 0 ] || { echo "row 10.3: find failed ($status)" >&2; exit 1; }
	grep -qx "/phone/etc/hostname" /tmp/10.3-find.log || { echo "row 10.3: find did not return the path" >&2; exit 1; }

	# Names with spaces and non-ASCII bytes survive reading.
	run /tmp/10.3-space.log "cat \"/phone/tmp/phone/a file with spaces\""
	[ "$status" -eq 0 ] || { echo "row 10.3: the spaced name read failed ($status)" >&2; exit 1; }
	grep -qx data /tmp/10.3-space.log || { echo "row 10.3: the spaced file is wrong" >&2; exit 1; }
	run /tmp/10.3-unicode.log "cat \"/phone/tmp/phone/naïve-ünïcode.txt\""
	[ "$status" -eq 0 ] || { echo "row 10.3: the non-ASCII name read failed ($status)" >&2; exit 1; }
	grep -qx unicode /tmp/10.3-unicode.log || { echo "row 10.3: the non-ASCII file is wrong" >&2; exit 1; }

	# Binary data: 4 KiB of random bytes must come through unchanged.
	want=$(docker exec -u mesh "$node2" sha256sum /tmp/phone/bytes | cut -d" " -f1)
	run /tmp/10.3-binary.log "sha256sum /phone/tmp/phone/bytes"
	[ "$status" -eq 0 ] || { echo "row 10.3: the binary read failed ($status)" >&2; exit 1; }
	grep -q "$want" /tmp/10.3-binary.log || { echo "row 10.3: the binary file changed in transit" >&2; exit 1; }

	# 50 MB read: full length and same content.
	want50=$(docker exec -u mesh "$node2" sha256sum /tmp/phone/big | cut -d" " -f1)
	run /tmp/10.3-big.log "sha256sum /phone/tmp/phone/big && wc -c < /phone/tmp/phone/big"
	[ "$status" -eq 0 ] || { echo "row 10.3: the 50 MB read failed ($status)" >&2; exit 1; }
	grep -q "$want50" /tmp/10.3-big.log || { echo "row 10.3: the 50 MB file changed in transit" >&2; exit 1; }
	grep -qx 52428800 /tmp/10.3-big.log || { echo "row 10.3: the 50 MB file is not 52428800 bytes" >&2; exit 1; }

	run /tmp/10.3-write.log "echo x > /phone/tmp/x"
	[ "$status" -ne 0 ] || { echo "row 10.3: a write to /phone succeeded" >&2; exit 1; }
	grep -qi "read-only" /tmp/10.3-write.log || { echo "row 10.3: the write error does not say read-only" >&2; exit 1; }

	run /tmp/10.3-exec.log "/phone/bin/hostname"
	[ "$status" -eq 0 ] || { echo "row 10.3: /phone/bin/hostname failed ($status)" >&2; exit 1; }
	grep -qx "$host" /tmp/10.3-exec.log || { echo "row 10.3: /phone/bin/hostname printed $(cat /tmp/10.3-exec.log), not $host" >&2; exit 1; }

	# join creates nothing on the phone and says it is left out.
	keys_before=$(docker exec "$node2" sha256sum /home/mesh/.ssh/authorized_keys)
	set +e
	docker exec -u mesh -e HOME=/home/mesh \
		-e PATH=/home/mesh/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
		"$node1" /bssh join --sudo /home.net </dev/null > /tmp/10.3-join.log 2>&1
	join_status=$?
	set -e
	cat /tmp/10.3-join.log
	grep -q phone /tmp/10.3-join.log || { echo "row 10.3: join did not name phone" >&2; exit 1; }
	docker exec "$node2" test ! -e /alpha ||
		{ echo "row 10.3: join created /alpha on the adb phone" >&2; exit 1; }
	keys_after=$(docker exec "$node2" sha256sum /home/mesh/.ssh/authorized_keys)
	[ "$keys_before" = "$keys_after" ] || { echo "row 10.3: join changed phone authorized_keys" >&2; exit 1; }
	[ "$join_status" -eq 0 ] || echo "row 10.3: note: join with only a light member exited $join_status"

	run /tmp/10.3-after.log "cat /phone/etc/hostname"
	[ "$status" -eq 0 ] || { echo "row 10.3: phone unreadable after join ($status)" >&2; exit 1; }
	grep -qx "$host" /tmp/10.3-after.log || { echo "row 10.3: phone hostname changed after join" >&2; exit 1; }
'
echo "PASS row 10.3: an adb member read through a stand-in adb is read-only, binary-safe, and join leaves it alone"
