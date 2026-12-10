#!/bin/sh
# Row 10.10: a light member that does not answer is left out of the session like
# any other offline member, instead of failing it.
#
#   tests/harness/row-10.10.sh
#
# One throwaway container as an ordinary user (mesh, HOME=/home/mesh) with
# FUSE, so a mount would succeed if bssh tried one. The network has the local
# machine and `router HOST light`, where HOST is a port on the container itself
# that nothing listens on: ssh is refused there at once (the test does not wait
# out a timeout, and a refusal is what an asleep machine's address gives too).
#
# Checks:
#   - `bssh home 'echo ok'` succeeds, prints ok, and does not print the mount
#     line "mounting router at /router";
#   - a path under the offline light member fails at once with "router is
#     offline", the same as any other offline member.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-10.10-$$-$(date +%s)
trap 'docker rm -f "$node" >/dev/null 2>&1 || :' EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 \
	--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined \
	"$image" sleep infinity >/dev/null
docker exec "$node" sh -c 'apk add --no-cache openssh-client fuse3 >/dev/null; adduser -D mesh; mkdir -p /router; chown mesh: /router'
docker cp "$BSSH_BIN" "$node:/bssh"
# A port nothing listens on: ssh is refused at once, as an asleep machine's
# address also is, so the test does not wait out a timeout.
docker exec "$node" sh -c "printf 'alpha local\nrouter 127.0.0.1:1 light\n' > /home.net; chown mesh: /home.net"

out=$(docker exec -u mesh -e HOME=/home/mesh "$node" timeout 60 /bssh /home.net 'echo ok' </dev/null 2>&1) \
	|| { echo "row 10.10: bssh failed with one offline light member:" >&2; echo "$out" >&2; exit 1; }
echo "$out"
[ "$out" = ok ] || { echo "row 10.10: bssh printed more than ok" >&2; exit 1; }
case $out in
*mounting*) echo "row 10.10: the offline light member was mounted" >&2; exit 1 ;;
esac

err=$(docker exec -u mesh -e HOME=/home/mesh "$node" timeout 60 /bssh /home.net 'ls /router' </dev/null 2>&1) && status=0 || status=$?
echo "$err"
[ "$status" -ne 0 ] || { echo "row 10.10: a path under the offline light member succeeded" >&2; exit 1; }
case $err in
*"router is offline"*) ;;
*) echo "row 10.10: the error does not say router is offline" >&2; exit 1 ;;
esac
echo "PASS row 10.10: an offline light member is left out, not mounted"
