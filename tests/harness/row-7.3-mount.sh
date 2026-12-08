#!/bin/sh
# Row 7.3, the failed-mount half: when the kernel refuses a FUSE mount (here a
# container with no-new-privileges), bssh says plainly that the mount was
# refused, not just a follow-up unmount error, and gives up at once.
#
#   tests/harness/row-7.3-mount.sh
#
# One throwaway container with FUSE and no-new-privileges: sshfs and fuse3
# install fine, ssh reaches itself, but the mount itself is refused. The
# network has alpha (local) and beta (this container over ssh) so both the
# front mount and the reverse mount are tried. The real owner's network is
# never used.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-7.3m-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 \
	--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined \
	--security-opt no-new-privileges "$image" sleep infinity >/dev/null
docker exec "$node" sh -c '
	apk add --no-cache sshfs fuse3 openssh-server openssh-client >/dev/null
	adduser -D mesh
	echo "mesh:mesh" | chpasswd
	ssh-keygen -A
	mkdir -p /home/mesh/.ssh /home/mesh/.config/bssh
	ssh-keygen -q -t ed25519 -N "" -f /home/mesh/.ssh/id_ed25519
	cp /home/mesh/.ssh/id_ed25519.pub /home/mesh/.ssh/authorized_keys
	printf "Host *\n\tStrictHostKeyChecking no\n\tUserKnownHostsFile /dev/null\n\tLogLevel ERROR\n" > /home/mesh/.ssh/config
	chmod 700 /home/mesh/.ssh
	printf "alpha local\nbeta mesh@localhost\n" > /home/mesh/.config/bssh/home.net
	mkdir -p /alpha
	mkdir -p /beta
	chown -R mesh: /home/mesh /alpha /beta
	/usr/sbin/sshd'
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 7.3 mount: $*" >&2; exit 1; }

start=$(date +%s)
out=$(timeout 60 docker exec -u mesh -e HOME=/home/mesh "$node" /bssh home </dev/null 2>&1) && fail "a session with a refused mount succeeded: $out"
elapsed=$(( $(date +%s) - start ))

# The refusal is reported against the mount point, with the mount program's
# own reason, not only as "unmounting ... failed".
echo "$out" | grep -q "bssh: /beta: .*Operation not permitted" ||
	fail "front mount refusal is not named plainly: $out"
echo "$out" | grep -q "bssh: mesh@localhost: /alpha: .*Operation not permitted" ||
	fail "reverse mount refusal is not named plainly: $out"
echo "$out" | grep -q "did not become a mount" &&
	fail "a refused mount waited for the timeout instead of failing at once: $out"
[ "$elapsed" -lt 10 ] || fail "a refused mount took ${elapsed}s; it must fail at once: $out"

exit 0
