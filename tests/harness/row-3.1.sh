#!/bin/sh
# Row 3.1: a path to a program runs it on that machine, with the current
# directory kept.
#
#   tests/harness/row-3.1.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs);
# node2 is beta. A session on alpha stands in /beta/tmp/w, a directory that is
# really beta's /tmp/w, and runs a program by path:
#
#   - an absolute path (/beta/tmp/w/tool.sh) and a relative one (./tool.sh)
#     must both run on beta: the program reads beta's /etc/hostname;
#   - the current directory is kept: the program's `.` is the same directory
#     as beta's /tmp/w (same inode), it reads `in` and writes `out` through
#     relative names, and the session sees that `out` at /beta/tmp/w/out;
#   - a program that changes its own directory does not move the shell.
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

cat >"$tmpd/tool.sh" <<'EOF'
#!/bin/sh
echo "host=$(cat /etc/hostname)"
echo "ino=$(ls -di . | cut -d' ' -f1)"
echo "ino-w=$(ls -di /tmp/w | cut -d' ' -f1)"
cat in > out
cd /
EOF
chmod +x "$tmpd/tool.sh"

cat >"$tmpd/cmds" <<'EOF'
mkdir -p /beta/tmp/w
echo net-in > /beta/tmp/w/in
cd /beta/tmp/w
/beta/tmp/w/tool.sh
echo "abs-out=$(cat out)"
rm -f out
./tool.sh
echo "rel-out=$(cat out)"
echo "shell-pwd=$(pwd)"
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
	beta_host=$(docker exec "$node2" hostname)

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1
	docker exec "$node2" sh -c "mkdir -p /tmp/w && chown mesh: /tmp/w"
	docker cp "$tmpd/tool.sh" "$node2:/tmp/w/tool.sh"
	docker exec "$node2" sh -c "chown mesh: /tmp/w/tool.sh && chmod 755 /tmp/w/tool.sh"

	got=$(docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net < "$tmpd/cmds")

	fail() { echo "row 3.1: $1" >&2; printf "%s\n" "$got" >&2; exit 1; }
	field() { printf "%s\n" "$got" | sed -n "s/^$1=//p"; }
	[ "$(field host | sort -u)" = "$beta_host" ] || fail "did not run on beta (host)"
	[ "$(field host | wc -l)" -eq 2 ] || fail "expected two runs on beta"
	[ "$(field ino)" = "$(field ino-w)" ] || fail "cwd was not beta /tmp/w"
	[ "$(field ino | sort -u | wc -l)" -eq 1 ] || fail "the two runs had different cwds"
	[ "$(field abs-out)" = net-in ] || fail "absolute path: out wrong: $(field abs-out)"
	[ "$(field rel-out)" = net-in ] || fail "relative path: out wrong: $(field rel-out)"
	[ "$(field shell-pwd)" = /beta/tmp/w ] || fail "the program changed the shell s cwd to $(field shell-pwd)"

	sleep 1
	if docker exec "$node1" mount | grep -q sshfs; then
		echo "row 3.1: sshfs mount left after the session" >&2; exit 1
	fi
'
echo "PASS row 3.1: a program path ran on its machine with the current directory kept"
