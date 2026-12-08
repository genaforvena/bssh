#!/bin/sh
# Row 1.2: `bssh join` sets a machine up, asks for admin rights once, and
# refuses a name that already exists in /.
#
#   tests/harness/row-1.2.sh
#
# Runs inside tests/harness/two-containers.sh: the bssh binary and a network
# file (alpha = this node, beta = the other) are put into node1, and join runs
# there. Checks:
#   - a name already present in / on any member stops the join, with nothing
#     created anywhere;
#   - after join, /alpha and /beta exist on both members;
#   - the privileged step goes through sudo (--sudo) when asked.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

"$root/tests/harness/two-containers.sh" '
	set -eux
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	docker exec "$node1" sh -c "
		mkdir -p /home/mesh/.ssh
		cat > /home/mesh/.ssh/config <<EOF
Host *
	StrictHostKeyChecking no
	UserKnownHostsFile /dev/null
	IdentityFile /keys/id_ed25519
	LogLevel ERROR
EOF
		chmod 700 /home/mesh/.ssh
		chown -R mesh: /home/mesh/.ssh"

	# A name with shell metacharacters is refused by the parser: join builds
	# `mkdir -p -- /<name>` and runs it through sh -c on every member.
	bad=$(mktemp -d)/bad.net
	printf "x;id local\n" > "$bad"
	docker cp "$bad" "$node1:/bad.net"
	if docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join /bad.net 2>/tmp/join.err; then
		echo "join accepted a name with a shell metacharacter" >&2; exit 1
	fi
	grep -q "not a machine name" /tmp/join.err
	docker exec "$node1" test ! -e /x

	docker exec "$node2" mkdir /beta
	if docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join /home.net 2>/tmp/join.err; then
		echo "join accepted an existing /beta" >&2; exit 1
	fi
	cat /tmp/join.err
	grep -q "already exists" /tmp/join.err
	for n in "$node1" "$node2"; do
		docker exec "$n" test ! -e /alpha
	done
	docker exec "$node2" rmdir /beta

	# The real join, through sudo for the privileged step.

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net
	for n in "$node1" "$node2"; do
		docker exec "$n" test -d /alpha
		docker exec "$n" test -d /beta
	done
'
echo "PASS row 1.2: join refused an existing name, then created both names on both members via sudo"
