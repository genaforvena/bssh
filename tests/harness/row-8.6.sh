#!/bin/sh
# Row 8.6: a full-screen program on the driver works from the interactive
# shell: no keystroke is eaten by bssh.
#
#   tests/harness/row-8.6.sh
#
# Through a real terminal (script(1) gives bssh a pty), on a one-machine
# network whose only member is `alpha local` (bssh itself, on the driver):
# vi is run three times and each time the keys typed include ones bssh's own
# line editor would act on (Ctrl-W, Ctrl-U, Tab). bssh must be out of the way
# while vi runs, so vi, not bssh, gets them; the files vi wrote prove it (vim
# keeps the raw control bytes):
#
#   /tmp/a   ihello<Ctrl-W>world<Esc>:wq   -> "hello^Wworld"
#   /tmp/b   iabcdefghij<Ctrl-U>X<Esc>:wq  -> "abcdefghij^UX"
#   /tmp/c   i<Tab>z<Esc>:wq               -> a tab then "z"
#
# If bssh ate a key, its file would be missing that byte. No FUSE: a single
# local machine mounts nothing.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)

suffix=$$-$(date +%s)
node=bssh-n1-$suffix
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --hostname "$node" \
	--memory 512m --cpus 1 \
	"${BSSH_IMAGE:-alpine:latest}" sleep infinity >/dev/null

docker cp "$root/bssh" "$node:/bssh"
docker exec "$node" sh -c '
	adduser -D mesh
	echo "mesh:mesh" | chpasswd
	apk add --no-cache util-linux vim >/dev/null
	printf "alpha local\n" > /home.net
	chown mesh: /home.net'

{
	sleep 2
	printf "vi /tmp/a\n"; sleep 2
	printf "ihello\027world\033"; sleep 1
	printf ":wq\n"; sleep 2
	printf "vi /tmp/b\n"; sleep 2
	printf "iabcdefghij\025X\033"; sleep 1
	printf ":wq\n"; sleep 2
	printf "vi /tmp/c\n"; sleep 2
	printf "i\tz\033"; sleep 1
	printf ":wq\n"; sleep 2
	printf "cat /tmp/a; cat /tmp/b; cat /tmp/c\n"; sleep 2
	printf "exit\n"; sleep 1
} | docker exec -i -u mesh -e HOME=/home/mesh -e TERM=xterm \
	"$node" script -qec "/bssh /home.net" /dev/null > /tmp/row-8.6-out 2>&1 || :
sed "s/\r//g" /tmp/row-8.6-out | cat -v > /tmp/row-8.6-clean

fail() {
	echo "row 8.6: $1" >&2
	cat /tmp/row-8.6-clean >&2
	exit 1
}
# Each line is what vi wrote: a key eaten by bssh would be missing from it.
grep -qx "hello\^Wworld" /tmp/row-8.6-clean || fail "Ctrl-W was eaten: /tmp/a is not hello^Wworld"
grep -qx "abcdefghij\^UX" /tmp/row-8.6-clean || fail "Ctrl-U was eaten: /tmp/b is not abcdefghij^UX"
grep -qx "$(printf '\tz')" /tmp/row-8.6-clean || fail "Tab was eaten: /tmp/c is not a tab then z"
# The shell prompt is back after :wq, so bssh survived each editor run.
[ "$(grep -c "alpha:" /tmp/row-8.6-clean)" -ge 4 ] || fail "the shell did not return after the editor quit"

echo "PASS row 8.6: a full-screen program on the driver got every keystroke"
