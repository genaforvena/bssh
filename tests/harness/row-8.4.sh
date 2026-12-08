#!/bin/sh
# Row 8.4: with a pipe or redirection no terminal is allocated: binary data
# arrives unchanged and stderr stays separate, also from an interactive session.
#
#   tests/harness/row-8.4.sh
#
# One throwaway container, one-machine network home (alpha local), run as the
# ordinary user mesh. The checks run inside a tmux pane, so bssh's own stdio is
# a real terminal (the interactive-session case) while the commands it is given
# have pipes and redirections:
#
#   - all 256 byte values survive `bssh home cat` unchanged;
#   - stdout and stderr of a command stay apart;
#   - a command fed by a pipe sees no terminal on stdin, even though bssh's
#     own stdin is the pane's terminal;
#   - the pane's terminal settings (stty -a) are the same after as before.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-8.4-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c '
	apk add --no-cache tmux sshfs >/dev/null
	adduser -D mesh
	mkdir -p /home/mesh/.config/bssh
	printf "alpha local\n" > /home/mesh/.config/bssh/home.net
	cat > /home/mesh/inner.sh <<"EOF"
#!/bin/sh
set -eu
cd /home/mesh
stty -a > before
# 1. every byte value through a pipe, unchanged. od is coreutils; printf %b
# writes the byte, except that NUL cannot pass a shell argument, so the
# expected file is built the same way and NUL is checked apart.
i=1
: > bin.in
while [ "$i" -lt 256 ]; do
	printf "\\$(printf %03o "$i")" >> bin.in
	i=$((i + 1))
done
bssh home cat < bin.in > bin.out
cmp bin.in bin.out
printf "a\000b" | bssh home cat > nul.out
[ "$(od -An -tx1 nul.out | tr -d " \n")" = 610062 ] || { od -An -tx1 nul.out; exit 1; }
# 2. stdout and stderr of a command stay apart.
bssh home "echo out; echo err >&2" > o 2> e
[ "$(cat o)" = out ] || { echo "stdout = [$(cat o)]"; exit 1; }
[ "$(cat e)" = err ] || { echo "stderr = [$(cat e)]"; exit 1; }
# 3. bssh stdin is this terminal, but a piped command must get no terminal.
echo x | bssh home "test -t 0 && echo TTY || echo NOTTY" > t0
[ "$(cat t0)" = NOTTY ] || { echo "piped command saw a tty: $(cat t0)"; exit 1; }
# 4. a command with its own redirection, from this terminal: no tty on it.
bssh home "test -t 0 < /dev/null && echo TTY || echo NOTTY" > t1
[ "$(cat t1)" = NOTTY ] || { echo "redirected command saw a tty: $(cat t1)"; exit 1; }
stty -a > after
cmp before after
echo "8.4 OK"
EOF
	chown -R mesh: /home/mesh'
docker cp "$BSSH_BIN" "$node:/usr/local/bin/bssh"

docker exec -u mesh -e HOME=/home/mesh "$node" tmux new-session -d -s t \
	'sh /home/mesh/inner.sh > /home/mesh/result 2>&1; echo "exit=$?" >> /home/mesh/result'
i=0
while ! docker exec -u mesh -e HOME=/home/mesh "$node" sh -c 'grep -q "^exit=" /home/mesh/result 2>/dev/null'; do
	i=$((i + 1))
	[ "$i" -lt 120 ] || { docker exec -u mesh -e HOME=/home/mesh "$node" cat /home/mesh/result >&2 || :; echo "row 8.4: timed out" >&2; exit 1; }
	sleep 1
done
out=$(docker exec -u mesh -e HOME=/home/mesh "$node" cat /home/mesh/result)
case $out in
*"8.4 OK"*"exit=0"*) ;;
*) echo "row 8.4: $out" >&2; exit 1 ;;
esac
exit 0
