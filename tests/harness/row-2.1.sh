#!/bin/sh
# Row 2.1: one-machine network: a corpus of scripts gives identical output and
# exit codes in sh and in bssh.
#
#   tests/harness/row-2.1.sh
#
# Starts one throwaway alpine container named bssh-*, copies the static bssh
# binary and tests/corpus into it, and runs tests/corpus/run.sh --bssh there:
# every case runs once under dash and once under bssh on a network file that is
# just `me local`, and stdout and exit status must match byte for byte. The
# container's own sh is busybox on alpine, so dash is installed for the
# reference side (run.sh uses sh when dash is absent). No FUSE is needed: with a
# single local machine there is nothing to mount.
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
docker cp "$root/tests" "$node:/tests"
docker exec "$node" sh -c 'printf "me local\n" > /home.net'
docker exec "$node" apk add --no-cache dash >/dev/null

docker exec "$node" sh -c 'cd / && /tests/corpus/run.sh --bssh "/bssh /home.net"'
echo "PASS row 2.1: one-machine bssh matched dash on every corpus case"
