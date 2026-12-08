#!/bin/sh
# Row 3.4: bssh says where a command ran when it was not the current machine.
#
#   tests/harness/row-3.4.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs);
# node2 is beta. "The current machine" is the one holding the shell's cwd:
#
#   - standing in /beta/tmp, `cat /etc/hostname` runs on beta, the current
#     machine: the output is exactly beta's name and nothing else;
#   - standing in /beta/tmp, /alpha/tmp/tool.sh runs on alpha: the output has
#     the program's token and bssh names alpha;
#   - standing in /alpha/tmp, a bare `only-beta` is found on beta: the output
#     has the token and bssh names beta.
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
echo TOKA
EOF
chmod +x "$tmpd/tool.sh"

cat >"$tmpd/only-beta" <<'EOF'
#!/bin/sh
echo TOKB
EOF
chmod +x "$tmpd/only-beta"

cat >"$tmpd/cmds" <<'EOF'
cd /beta/tmp
echo "same=$(cat /etc/hostname 2>&1)"
echo "alpha=$(/alpha/tmp/tool.sh 2>&1 | tr '\n' ' ')"
cd /alpha/tmp
echo "beta=$(only-beta 2>&1 | tr '\n' ' ')"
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
	docker exec "$node2" sh -c "mkdir -p /tmp && chown mesh: /tmp"
	docker exec "$node1" sh -c "mkdir -p /tmp"
	docker cp "$tmpd/tool.sh" "$node1:/tmp/tool.sh"
	docker exec "$node1" sh -c "chown mesh: /tmp/tool.sh && chmod 755 /tmp/tool.sh"
	docker cp "$tmpd/only-beta" "$node2:/usr/local/bin/only-beta"
	docker exec "$node2" sh -c "chmod 755 /usr/local/bin/only-beta"

	got=$(docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net < "$tmpd/cmds")

	fail() { echo "row 3.4: $1" >&2; printf "%s\n" "$got" >&2; exit 1; }
	field() { printf "%s\n" "$got" | sed -n "s/^$1=//p"; }
	# The path case needs only 3.1 s exec, so it is checked first: it is the
	# evidence specific to this row. The bare-name cases also need 3.2/3.3.
	case $(field alpha) in
	*TOKA*) ;;
	*) fail "the alpha program did not run: $(field alpha)" ;;
	esac
	case $(field alpha) in
	*alpha*) ;;
	*) fail "running on alpha from beta was not announced: $(field alpha)" ;;
	esac
	[ "$(field same)" = "$beta_host" ] || fail "a command on the current machine was announced or altered: $(field same)"
	case $(field beta) in
	*TOKB*) ;;
	*) fail "only-beta did not run: $(field beta)" ;;
	esac
	case $(field beta) in
	*beta*) ;;
	*) fail "running on beta from alpha was not announced: $(field beta)" ;;
	esac

	sleep 1
	if docker exec "$node1" mount | grep -q sshfs; then
		echo "row 3.4: sshfs mount left after the session" >&2; exit 1
	fi
'
echo "PASS row 3.4: bssh said where a command ran whenever it was not the current machine"
