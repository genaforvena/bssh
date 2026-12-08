#!/bin/sh
# Row 1.1: the harness starts two sshd containers and removes them afterwards.
#
#   tests/harness/row-1.1.sh
#
# Checks the real properties, not just the script's exit status: both containers
# are alive and reachable while the command runs, one node can ssh into the
# other, and no container that was not there before is left behind when it ends.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
before=$(docker ps -a --filter 'name=bssh-n1-' --format '{{.Names}}' | sort)
"$root/two-containers.sh" '
	set -eu
	for n in "$node1" "$node2"; do
		[ "$(docker inspect -f "{{.State.Running}}" "$n")" = true ]
		[ "$(docker inspect -f "{{.HostConfig.Memory}}" "$n")" = 536870912 ]
	done
	docker exec "$node1" ssh -i /keys/id_ed25519 \
		-o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR \
		"$node2" sh -c "hostname; echo over-ssh > /tmp/probe && cat /tmp/probe"
'
after=$(docker ps -a --filter 'name=bssh-n1-' --format '{{.Names}}' | sort)
if [ "$before" != "$after" ]; then
	echo "FAIL: harness left containers behind:" >&2
	printf '%s\n%s\n' "$before" "$after" | sort | uniq -u >&2
	exit 1
fi
echo "PASS row 1.1: two sshd containers, ssh between them, all removed"
