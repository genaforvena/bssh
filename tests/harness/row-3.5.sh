#!/bin/sh
# Row 3.5: exit status, stdin, stdout, stderr, odd filenames and Ctrl-C behave
# as they do locally.
#
#   tests/harness/row-3.5.sh
#
# Runs inside tests/harness/two-containers.sh. node1 is alpha (where bssh runs);
# node2 is beta. A session on alpha is fed a script of commands; the same script
# runs under `sh` on alpha, and stdout and stderr must match line for line:
#
#   - a failing command keeps its status, and `$?` after a pipeline is the last
#     command's;
#   - stdin reaches a command, and a command reads only what it needs;
#   - stdout and stderr stay separate streams;
#   - filenames with a space, a quote and a newline round-trip through globs;
#   - a final line without a newline is not merged with the next output;
#   - SIGINT while a command runs reaches it: a session sleeps, bssh's process
#     group is signalled, and the shell survives to run another command.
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

# Recorded script: prints one line per fact, on stdout and stderr, so the two
# records can be diffed.
cat >"$tmpd/probe.sh" <<'EOF'
d=$(mktemp -d)
cd "$d"
false
echo "status-false=$?"
sh -c 'exit 7'
echo "status-7=$?"
printf 'x\n' | true
echo "pipeline=$?"
printf 'a\nb\n' | { read -r first; echo "read=$first"; }
echo 'out'
echo 'err' >&2
mkdir g
touch "g/a b" "g/c'd" "g/$(printf 'e\nf')"
for f in g/*; do printf 'file=%s\n' "$f"; done
printf 'no-newline' > nl
cat nl; echo " <-after-nl"
echo "done"
EOF

# Ctrl-C: the session sleeps, is signalled, and must then run another command.
cat >"$tmpd/interrupt.sh" <<'EOF'
sleep 30
echo "after-int=$?"
echo "still-here"
EOF

# Signals the process group of the session's bssh, so both bssh and the
# running command receive SIGINT.
cat >"$tmpd/sigint.sh" <<'EOF'
# The containers have no ps with -p; /proc/<pid>/stat field 5 is the group.
p=$(pgrep -f "^/bssh /home.net" | head -n 1)
pg=$(awk "{print \$5}" "/proc/$p/stat")
kill -INT -"$pg"
EOF

"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\nbeta %s\n" "$node2" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	docker cp "$tmpd/probe.sh" "$node1:/probe.sh"
	docker cp "$tmpd/interrupt.sh" "$node1:/interrupt.sh"
	docker cp "$tmpd/sigint.sh" "$node1:/sigint.sh"
	# The reverse mount needs an sftp-server on the driver.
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

	local_out=$(docker exec -u mesh -e HOME=/home/mesh "$node1" sh /probe.sh 2>/dev/null)
	local_err=$(docker exec -u mesh -e HOME=/home/mesh "$node1" sh /probe.sh 2>&1 1>/dev/null)
	printf "sh /probe.sh\nexit\n" | docker exec -u mesh -e HOME=/home/mesh -i "$node1" \
		/bssh /home.net > /tmp/row-3.5-out 2> /tmp/row-3.5-err || :
	# The session announces its mounts on stderr; that is not the script s.
	grep -v "^mounting " /tmp/row-3.5-err > /tmp/row-3.5-err2 || :
	session_out=$(cat /tmp/row-3.5-out)
	session_err=$(cat /tmp/row-3.5-err2)
	if [ "$local_out" != "$session_out" ]; then
		echo "row 3.5: stdout differs from sh:" >&2
		printf "%s\n" "$local_out" > /tmp/row-3.5-local
		printf "%s\n" "$session_out" > /tmp/row-3.5-session
		diff /tmp/row-3.5-local /tmp/row-3.5-session >&2 || :
		exit 1
	fi
	if [ "$local_err" != "$session_err" ]; then
		echo "row 3.5: stderr differs from sh: [$local_err] vs [$session_err]" >&2
		exit 1
	fi

	# SIGINT: feed the session from a fifo, signal it after the sleep has
	# begun, then type another command. `sleep 30` must die, so this returns
	# promptly, and the shell must survive to run the next command.
	mkfifo "$tmpd/f"
	(docker exec -u mesh -e HOME=/home/mesh -i "$node1" /bssh /home.net \
		< "$tmpd/f" > /tmp/row-3.5-int 2>&1) &
	session_pid=$!
	exec 9<> "$tmpd/f"
	printf "sh /interrupt.sh\n" >&9 || :
	sleep 3
	docker exec "$node1" sh /sigint.sh || :
	sleep 2
	printf "echo ran-after\nexit\n" >&9 || :
	exec 9>&-
	wait "$session_pid" || :
	grep -q "ran-after" /tmp/row-3.5-int || {
		echo "row 3.5: SIGINT ended the session:" >&2; cat /tmp/row-3.5-int >&2; exit 1; }
	grep -q "still-here" /tmp/row-3.5-int || {
		echo "row 3.5: the interrupted command did not continue:" >&2
		cat /tmp/row-3.5-int >&2; exit 1; }
'
echo "PASS row 3.5: exit status, stdin, streams, odd names and SIGINT matched local sh"
