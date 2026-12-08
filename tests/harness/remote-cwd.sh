#!/bin/sh
# Remote cwd mapping: a command that runs on another member while the shell
# stands on the driver, outside every /<machine> tree, must start in the same
# directory there.
#
#   tests/harness/remote-cwd.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs);
# node2 is beta. A script kept on alpha in a directory of its own (not under
# /<machine>) is run through a path into beta's tree, so it executes on beta
# while the shell's cwd is alpha's /tmp/... . beta sees alpha's tree at /alpha,
# so the command must find itself in /alpha<that dir>, not fail with
# "cd: can't cd to <dir>".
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

cat >"$tmpd/cmds" <<'EOF'
cd /tmp/remote-cwd
/beta/bin/pwd
/beta/bin/ls marker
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
		chown -R mesh: /home/mesh
		mkdir -p /tmp/remote-cwd
		: > /tmp/remote-cwd/marker
		chown -R mesh: /tmp/remote-cwd"

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	got=$(docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net < "$tmpd/cmds" 2>&1) || {
		echo "row remote-cwd: session failed:" >&2; printf "%s\n" "$got" >&2; exit 1; }
	# The command ran on beta (pwd is beta) and started in alpha /tmp/remote-cwd.
	case $got in
	*"can.t cd"*|*"No such file"*|*chdir*) echo "row remote-cwd: remote cd failed:" >&2; printf "%s\n" "$got" >&2; exit 1 ;;
	esac
	printf "%s\n" "$got" | grep -q "^/alpha/tmp/remote-cwd$" ||
		{ echo "row remote-cwd: pwd on beta was not /alpha/tmp/remote-cwd:" >&2; printf "%s\n" "$got" >&2; exit 1; }
	printf "%s\n" "$got" | grep -qx marker ||
		{ echo "row remote-cwd: the file of the cwd was not visible on beta:" >&2; printf "%s\n" "$got" >&2; exit 1; }
'
echo "PASS remote-cwd: a command on another member started in the driver's directory"
