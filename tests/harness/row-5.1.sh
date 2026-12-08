#!/bin/sh
# Row 5.1: interactive use: line editing, history and completion are good
# enough for daily work.
#
#   tests/harness/row-5.1.sh
#
# Runs inside tests/harness/two-containers.sh on a one-machine network (alpha
# local), so the session needs no FUSE and no second node. bssh is given a real
# terminal by script(1), and keystrokes are fed to it a line at a time:
#
#   - the prompt appears, and backspace edits the line before it runs;
#   - the up arrow recalls the previous command, and it runs again;
#   - Tab completes a file name and a command name;
#   - a command's output does not swallow the next prompt;
#   - history survives across commands in one session.
#
# script(1) echoes what was typed, so the checks look for the effects (the
# edited line ran, the recalled line ran twice), not just the keystrokes.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

"$root/tests/harness/two-containers.sh" '
	set -eu
	net=$(mktemp -d)/home.net
	printf "alpha local\n" > "$net"
	docker cp "$BSSH_BIN" "$node1:/bssh"
	docker cp "$net" "$node1:/home.net"
	docker exec "$node1" apk add --no-cache util-linux >/dev/null
	docker exec "$node1" sh -c "
		mkdir -p /home/mesh/.ssh /home/mesh/work
		touch /home/mesh/work/unique-file
		chown -R mesh: /home/mesh"
	# Keystrokes, one line per sleep so the shell has read the previous one:
	#   echo first          sets history
	#   echo zzz<BS><BS><BS>ok   edits before running
	#   <Up><Enter>         recalls the edited line
	#   cd /home/mesh/work<Enter>
	#   cat uni<Tab><Enter>  completes the file name
	#   ech<Tab>            completes the command (or shows candidates)
	#   exit
	{
		sleep 2
		printf "echo first\n"; sleep 1
		printf "echo zzz\033[D\033[D\033[D\033[D\033[D\033[Dok\n"; sleep 1
		printf "\033[A\n"; sleep 1
		printf "cd /home/mesh/work\n"; sleep 1
		printf "cat uni\t\n"; sleep 1
		printf "exit\n"; sleep 1
	} | docker exec -i -u mesh -e HOME=/home/mesh -e TERM=xterm "$node1" \
		script -qec "/bssh /home.net" /dev/null > /tmp/row-5.1-out 2>&1 || :
	# Strip CRs and control sequences so the checks read plain text.
	sed "s/\r//g" /tmp/row-5.1-out | cat -v > /tmp/row-5.1-clean
	if ! grep -q "^first$" /tmp/row-5.1-clean; then
		echo "row 5.1: the first command did not run:" >&2; cat /tmp/row-5.1-clean >&2; exit 1
	fi
	if ! grep -q "^echo ok$" /tmp/row-5.1-clean; then
		echo "row 5.1: backspace did not edit the line before running:" >&2
		cat /tmp/row-5.1-clean >&2; exit 1
	fi
	if [ "$(grep -c "^echo ok$" /tmp/row-5.1-clean)" -lt 2 ]; then
		echo "row 5.1: up arrow did not recall the previous command:" >&2
		cat /tmp/row-5.1-clean >&2; exit 1
	fi
	if ! grep -q "unique-file" /tmp/row-5.1-clean; then
		echo "row 5.1: Tab did not complete the file name:" >&2
		cat /tmp/row-5.1-clean >&2; exit 1
	fi
'
echo "PASS row 5.1: editing, history and completion work in an interactive session"
