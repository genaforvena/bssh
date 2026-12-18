#!/bin/sh
# Attack on two shell fixes of 2026-12-15 with two real containers (#725, a
# plain path under a name no machine has, bd56be1; and a member's name typed as
# a command, 018b5a9): node1 is alpha (where bssh runs), node2 is beta, joined
# and mounted. The unit tests run in a network that mounts nothing, so the
# "a real directory is an ordinary path" escape of bd56be1 never fires there.
#
#   tests/harness/row-9.11-attack.sh [PATH-TO-BSSH]   # default: a fresh HEAD build
#
# Every bssh run gets XDG_STATE_HOME=/tmp/state, so the owner's usage log never
# sees this run. bssh and the command scripts run as mesh, an ordinary user
# with sudo; scripts are fed on stdin to `bssh /home.net`.
#
# Run 1, a /nosuchmachine directory on BOTH machines:
#   - `cat /nosuchmachine/alpha.txt` reads alpha's directory (the driver's own /
#     is what bssh sees), status 0;
#   - `cat /nosuchmachine/etc/hostname` reads alpha's view, where nothing is
#     under etc: the program's own "No such file" is right, status 1.
# Run 2, no such directory on alpha, still one on beta:
#   - `cat /nosuchmachine/etc/hostname` says "is not a machine of home", 1.
# Run 3, BSSH_SKIP=beta: `cat /beta/etc/hostname` says "beta is offline", 1.
# Run 4: `beta command -v sh` says beta is a machine (127); a bare `nosuchcmd`
#   keeps the plain `no command` (127).
# Run 6: from the session start at /, `beta/etc/hostname` prints beta's own
#   container name (the name is a path into the mount); from /home/mesh a
#   relative `beta` is an ordinary missing path in ls's own words, non-zero.
# Run 5: an unreachable light `router` is not mounted and the unknown name is
#   still reported. Run 6 comes before 5 only in the file; 5 changes the
#   network file and must stay last.
#
# The containers get /dev/fuse and SYS_ADMIN (as row-1.3.sh does): without
# them join prints "mounting ... at /beta" and /beta stays an empty directory,
# so a "pass" proves nothing about the mounted member.
set -eu
[ $# -le 1 ] || { echo "usage: $0 [PATH-TO-BSSH]" >&2; exit 2; }
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
# A binary given is used as it is, so an older commit can be tried.
if [ $# -eq 1 ]; then
	BSSH_BIN=$1
else
	BSSH_BIN=$root/bssh
	(cd "$root" && CGO_ENABLED=0 go build -o "$BSSH_BIN" ./cmd/bssh)
fi
export BSSH_BIN
# A real member mount is the point of this attack: every other harness that
# mounts sets the same three flags (row-1.3.sh and the rest).
BSSH_DOCKER_ARGS="--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined"
export BSSH_DOCKER_ARGS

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
	docker exec -u mesh "$node1" sudo mkdir /nosuchmachine
	docker exec -u mesh "$node1" sh -c "echo alpha-here | sudo tee /nosuchmachine/alpha.txt >/dev/null"
	docker exec -u mesh "$node2" sh -c "sudo mkdir -p /nosuchmachine/etc && echo beta-host | sudo tee /nosuchmachine/etc/hostname >/dev/null"

	docker exec -u mesh -e HOME=/home/mesh "$node1" /bssh join --sudo /home.net >/dev/null 2>&1

	# bsshrun [ENV...]: feed the script on stdin to bssh on alpha.
	bsshrun() {
		docker exec -u mesh -e HOME=/home/mesh -e XDG_STATE_HOME=/tmp/state "$@" \
			-i "$node1" /bssh /home.net 2>&1
	}
	fail() { echo "attack: $*" >&2; echo "--- output was:" >&2; echo "$got" >&2; exit 1; }

	got=$(printf "cat /nosuchmachine/alpha.txt 2>&1; echo st=\$?\ncat /nosuchmachine/etc/hostname 2>&1; echo st=\$?\n" | bsshrun)
	echo "run 1: $got"
	# alpha is alpine, so cat is busybox and words a missing file its own way;
	# only the path and the reason are asserted.
	case $got in
	*"alpha-here
st=0
"*"/nosuchmachine/etc/hostname"*"No such file or directory
st=1") ;;
	*) fail "a real /nosuchmachine on the driver is not an ordinary path" ;;
	esac

	docker exec -u mesh "$node1" sudo rm -rf /nosuchmachine
	got=$(printf "cat /nosuchmachine/etc/hostname 2>&1; echo st=\$?\n" | bsshrun)
	echo "run 2: $got"
	case $got in
	*"nosuchmachine is not a machine of home: it has alpha, beta; bssh show home lists them
st=1") ;;
	*) fail "with no directory on alpha the path is not named as no machine" ;;
	esac
	case $got in
	*beta-host*) fail "the member directory at the same path was read through the driver root" ;;
	esac

	got=$(printf "cat /beta/etc/hostname 2>&1; echo st=\$?\n" | bsshrun -e BSSH_SKIP=beta)
	echo "run 3: $got"
	case $got in
	*"beta is offline
st=1") ;;
	*) fail "a skipped member does not say it is offline" ;;
	esac

	# `beta command -v sh` never reaches command -v: the word beta is looked
	# up as a program first and refused (127), which is the fix this run pins.
	got=$(printf "beta command -v sh 2>&1; echo st=\$?\nnosuchcmd 2>&1; echo st=\$?\n" | bsshrun)
	echo "run 4: $got"
	case $got in
	*"\"beta\": no command (beta is a machine of home, not a command: \`cd /beta\` runs commands there; write files under \$HOME there)
st=127
"*) ;;
	*) fail "a member name as a command does not say how to run there" ;;
	esac
	case $got in
	*"\"nosuchcmd\": no command
st=127") ;;
	*) fail "a bare unknown command lost its plain line" ;;
	esac

	# Run 6: a member name as a path ARGUMENT. The session starts at /, where
	# beta itself IS the member mount: the beta tree must be reachable. From
	# /home/mesh, a real directory with nothing named beta, it is an ordinary
	# missing path with the status ls gives for a missing one.
	got=$(printf "pwd\nls beta/etc >/dev/null 2>&1; echo ls=\$?\ncat beta/etc/hostname 2>&1; echo cat=\$?\ncd /home/mesh\nls beta 2>&1; echo rel=\$?\n" | bsshrun)
	echo "run 6: $got"
	case $got in
	*"mounting"*"at /beta"*) ;;
	*) fail "beta was not mounted, so run 6 says nothing about the mounted case" ;;
	esac
	case $got in
	*"ls=0"*) ;;
	*) fail "from / the member name did not reach the member tree" ;;
	esac
	case $got in
	*"$node2
cat=0"*) ;;
	*) fail "beta/etc/hostname does not print the beta container name" ;;
	esac
	# ls is the machine own binary (coreutils gives 2, busybox 1), so only
	# the program line and a non-zero status are pinned.
	case $got in
	*"ls: beta: No such file or directory"*"rel="[12]) ;;
	*) fail "from a real directory a member name was not an ordinary missing path" ;;
	esac

	# Run 5: a light member that does not answer is not mounted by the check,
	# and its own /nosuchmachine does not make the name a real path.
	printf "alpha local\nbeta %s\nrouter 127.0.0.1:1 light\n" "$node2" > "$net"
	docker cp "$net" "$node1:/home.net"
	got=$(printf "cat /nosuchmachine/etc/hostname 2>&1; echo st=\$?\n" | bsshrun)
	echo "run 5: $got"
	case $got in
	*"nosuchmachine is not a machine of home: it has alpha, beta, router"*"st=1") ;;
	*) fail "with an unreachable light member the unknown name is not reported" ;;
	esac
	case $got in
	*mounting*"at /router"*) fail "the check mounted the light member" ;;
	esac
'
echo "PASS attack: unknown-machine paths and a member name as a command, with a mounted member"
