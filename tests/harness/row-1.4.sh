#!/bin/sh
# Row 1.4: a path inside `sh -c` or a script file resolves on a remote machine.
#
#   tests/harness/row-1.4.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs);
# node2 is beta. Inside a session on alpha, /beta/etc/hostname must be beta's
# hostname both from `sh -c '...'` and from a script file kept on beta and run
# as `sh /beta/tmp/script.sh` -- and each of those must execute on beta
# (`uname -n`), not merely read the mount from alpha.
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

tmpd=$(mktemp -d)
export tmpd
trap 'rm -rf "$tmpd"' EXIT
# Session input: one path test through sh -c, then a script file written to
# beta and run from there. `uname -n` says which machine the process ran on.
cat >"$tmpd/cmds" <<'EOF'
cat > /beta/tmp/shc.sh <<'X'
uname -n
cat /beta/etc/hostname
X
/beta/bin/sh -c 'uname -n; cat /beta/etc/hostname'
/beta/bin/sh /beta/tmp/shc.sh
exit
EOF

"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	docker cp "$tmpd/cmds" "$node1:/cmds"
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
	docker exec "$node2" hostname > /tmp/beta-hostname

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	got=$(docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net < "$tmpd/cmds")
	want=$(cat /tmp/beta-hostname)
	[ "$got" = "$want
$want
$want
$want" ] || {
		echo "row 1.4: sh -c and script file gave:" >&2; echo "$got" >&2
		echo "want $want (uname) and $want (hostname) twice" >&2; exit 1; }
'
echo "PASS row 1.4: paths inside sh -c and a script file resolved on the remote machine"
