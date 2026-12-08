#!/bin/sh
# Row 7.6: join can be run again after it stopped half way.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN
"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	for n in "$node1" "$node2"; do docker exec "$n" apk add --no-cache sudo >/dev/null; done
	docker exec "$node1" sh -c "
		mkdir -p /home/mesh/.ssh
		printf \"Host *\n StrictHostKeyChecking no\n UserKnownHostsFile /dev/null\n IdentityFile /home/mesh/.ssh/id_ed25519\n LogLevel ERROR\n\" > /home/mesh/.ssh/config
		chmod 700 /home/mesh/.ssh; chown -R mesh: /home/mesh"
	join() { docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join /home.net 2>&1; }
	join >/dev/null
	# beta loses its half, as if the join had stopped at the password there.
	docker exec "$node2" sh -c "rm /beta && rmdir /alpha"
	out=$(join)
	case $out in *"alpha: already joined"*"beta: creating"*) ;; *) echo "row 7.6: $out" >&2; exit 1 ;; esac
	docker exec "$node2" sh -c "test -L /beta && test -d /alpha"
	out=$(join)
	case $out in *"creating"*) echo "row 7.6: third run created something: $out" >&2; exit 1 ;; esac
'
echo "PASS row 7.6"
