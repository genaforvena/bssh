#!/bin/sh
# Row 3.3: a missing bare name is looked up in network-file order; then
# `no command`, exit 127.
#
#   tests/harness/row-3.3.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs);
# node2 is beta. A program called `only-beta` is on beta's PATH and nowhere
# else, and the network file lists alpha then beta:
#
#   - standing in /alpha/tmp (alpha holds the cwd), `only-beta` is not there,
#     so it is found on beta and runs there;
#   - `nosuchcmd` is nowhere: stderr says `bssh: "nosuchcmd": no command` and the
#     status is 127;
#   - the shell keeps running after that (a following command still runs).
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

cat >"$tmpd/only-beta" <<'EOF'
#!/bin/sh
echo "host=$(cat /etc/hostname)"
echo "pwd=$(pwd -P)"
EOF
chmod +x "$tmpd/only-beta"

cat >"$tmpd/cmds" <<'EOF'
mkdir -p /alpha/tmp
cd /alpha/tmp
only-beta
msg=$(nosuchcmd 2>&1) && status=0 || status=$?
echo "status=$status"
echo "msg=$msg"
echo "still-running=yes"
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
	docker cp "$tmpd/only-beta" "$node2:/usr/local/bin/only-beta"
	docker exec "$node2" sh -c "chmod 755 /usr/local/bin/only-beta && mkdir -p /tmp && chown mesh: /tmp"
	docker exec "$node1" sh -c "mkdir -p /tmp && chown mesh: /tmp"

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	got=$(docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net < "$tmpd/cmds")

	fail() { echo "row 3.3: $1" >&2; printf "%s\n" "$got" >&2; exit 1; }
	field() { printf "%s\n" "$got" | sed -n "s/^$1=//p"; }
	[ "$(field host)" = "$beta_host" ] || fail "only-beta did not fall back to beta (host $(field host))"
	[ "$(field pwd)" = /alpha/tmp ] || fail "only-beta s . was $(field pwd), not the shell s /alpha/tmp"
	[ "$(field status)" = 127 ] || fail "nosuchcmd status $(field status), want 127"
	case $(field msg) in
	*"bssh: \"nosuchcmd\""*"no command"*) ;;
	*) fail "nosuchcmd said $(field msg), want bssh: \"nosuchcmd\": no command" ;;
	esac
	[ "$(field still-running)" = yes ] || fail "the shell did not keep running after nosuchcmd"

	sleep 1
	if docker exec "$node1" mount | grep -q sshfs; then
		echo "row 3.3: sshfs mount left after the session" >&2; exit 1
	fi
'
echo "PASS row 3.3: a missing bare name was looked up in network-file order, then no command, 127"
