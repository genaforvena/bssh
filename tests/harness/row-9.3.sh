#!/bin/sh
# Row 9.3: `bssh NAME COMMAND` from a systemd user unit (no terminal, `env -i`
# plus PATH): output, stderr and exit status come back, a command that would
# prompt fails instead of waiting, and a member needing a password for join
# says to run `bssh join NAME`.
#
#   tests/harness/row-9.3.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs),
# node2 is beta.
#
# The containers have no systemd, so the session runs under `setsid` with
# `env -i PATH=... HOME=...`, stdin /dev/null and no controlling terminal: the
# environment a user unit gives a program. That approximation is the point of
# the row, not a detail hidden here.
#
# Phase A: stdout, stderr and the exit status of a command come back, separately.
# Phase B: a command that reads the terminal fails at once instead of waiting
#          for input nobody can type.
# Phase C: beta no longer accepts the key and wants a password; bssh must fail
#          quickly, saying to run `bssh join beta`, never sit at a prompt.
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

"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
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
	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	# unit: run bssh as a user unit would: no terminal (setsid), an empty
	# environment but PATH and HOME, stdin /dev/null. Writes stdout to $1,
	# stderr to $2 (as host files), and prints the exit status. busybox
	# setsid does not pass the child status through, so the child writes it
	# to a file.
	unit() {
		out=$1; err=$2; shift 2
		rm -f "$out" "$err"
		docker exec -u mesh -e OUT="$out" -e ERR="$err" "$node1" setsid env -i \
			OUT="$out" ERR="$err" \
			PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin \
			HOME=/home/mesh sh -c "timeout 60 /bssh \"\$@\" </dev/null > \"\$OUT\" 2> \"\$ERR\"; echo \$? > /tmp/9.3-status" \
			sh "$@"
		docker cp "$node1:$out" "$out" >/dev/null 2>&1 || :
		docker cp "$node1:$err" "$err" >/dev/null 2>&1 || :
		docker exec "$node1" cat /tmp/9.3-status
	}

	# Phase A: output, stderr and exit status come back, separately.
	status=$(unit /tmp/9.3-out /tmp/9.3-err /home.net "echo out; echo err >&2; exit 7")
	cat /tmp/9.3-out /tmp/9.3-err
	[ "$status" -eq 7 ] || { echo "row 9.3: exit status $status, want 7" >&2; exit 1; }
	[ "$(cat /tmp/9.3-out)" = out ] || { echo "row 9.3: stdout is not just \"out\"" >&2; exit 1; }
	# The command stderr comes back on stderr (bssh progress lines share
	# it), and never on stdout.
	grep -qx err /tmp/9.3-err || { echo "row 9.3: the command stderr did not come back" >&2; exit 1; }

	# Phase B: a command that would prompt on the terminal fails at once.
	start=$(date +%s)
	status=$(unit /tmp/9.3-p-out /tmp/9.3-p-err /home.net "read x </dev/tty")
	elapsed=$(( $(date +%s) - start ))
	cat /tmp/9.3-p-out /tmp/9.3-p-err
	[ "$status" -ne 124 ] || { echo "row 9.3: a command asking the terminal hung" >&2; exit 1; }
	[ "$status" -ne 0 ] || { echo "row 9.3: reading the terminal succeeded with no terminal" >&2; exit 1; }
	[ "$elapsed" -lt 15 ] || { echo "row 9.3: the prompting command took ${elapsed}s" >&2; exit 1; }

	# Phase C: beta wants a password now. bssh must not wait at a prompt; it
	# must say to run bssh join beta.
	docker exec "$node2" sh -c "rm -f /home/mesh/.ssh/authorized_keys"
	start=$(date +%s)
	status=$(unit /tmp/9.3-j-out /tmp/9.3-j-err /home.net true)
	elapsed=$(( $(date +%s) - start ))
	cat /tmp/9.3-j-out /tmp/9.3-j-err
	[ "$status" -ne 124 ] || { echo "row 9.3: bssh hung on a member wanting a password" >&2; exit 1; }
	[ "$status" -ne 0 ] || { echo "row 9.3: bssh succeeded while beta wanted a password" >&2; exit 1; }
	[ "$elapsed" -lt 20 ] || { echo "row 9.3: bssh took ${elapsed}s on a member wanting a password" >&2; exit 1; }
	grep -q "bssh join beta" /tmp/9.3-j-err /tmp/9.3-j-out ||
		{ echo "row 9.3: the error does not say to run bssh join beta" >&2; exit 1; }
'
echo "PASS row 9.3: a unit gets output, stderr and status; prompts fail at once; a password member says bssh join"
