#!/bin/sh
# Row 3.2: a bare name runs on the machine holding the current directory.
#
#   tests/harness/row-3.2.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs);
# node2 is beta. Each machine has a program called `hello` on its PATH, and
# each one prints its own hostname:
#
#   - standing in /beta/tmp/w, `hello` is beta's program;
#   - standing in /alpha/tmp, `hello` is alpha's program;
#   - the program's `.` is the directory the shell stood in.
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

cat >"$tmpd/hello" <<'EOF'
#!/bin/sh
echo "host=$(cat /etc/hostname)"
echo "pwd=$(pwd)"
EOF
chmod +x "$tmpd/hello"

cat >"$tmpd/cmds" <<'EOF'
mkdir -p /beta/tmp/w /alpha/tmp
cd /beta/tmp/w
hello
cd /alpha/tmp
hello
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
	alpha_host=$(docker exec "$node1" hostname)
	beta_host=$(docker exec "$node2" hostname)
	for n in "$node1" "$node2"; do
		docker cp "$tmpd/hello" "$n:/usr/local/bin/hello"
		docker exec "$n" sh -c "chmod 755 /usr/local/bin/hello"
	done
	docker exec "$node2" sh -c "mkdir -p /tmp/w && chown mesh: /tmp/w"
	docker exec "$node1" sh -c "mkdir -p /tmp && chown mesh: /tmp"

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	got=$(docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net < "$tmpd/cmds")

	fail() { echo "row 3.2: $1" >&2; printf "%s\n" "$got" >&2; exit 1; }
	field() { printf "%s\n" "$got" | sed -n "s/^$1=//p"; }
	[ "$(field host | wc -l)" -eq 2 ] || fail "expected two runs"
	[ "$(field host | sed -n 1p)" = "$beta_host" ] || fail "in /beta/tmp/w, hello ran on $(field host | sed -n 1p), not beta"
	[ "$(field host | sed -n 2p)" = "$alpha_host" ] || fail "in /alpha/tmp, hello ran on $(field host | sed -n 2p), not alpha"
	[ "$(field pwd | sed -n 1p)" = /beta/tmp/w ] || fail "in /beta/tmp/w, the program s . was $(field pwd | sed -n 1p)"
	[ "$(field pwd | sed -n 2p)" = /alpha/tmp ] || fail "in /alpha/tmp, the program s . was $(field pwd | sed -n 2p)"

	sleep 1
	if docker exec "$node1" mount | grep -q sshfs; then
		echo "row 3.2: sshfs mount left after the session" >&2; exit 1
	fi
'
echo "PASS row 3.2: a bare name ran on the machine holding the current directory"
