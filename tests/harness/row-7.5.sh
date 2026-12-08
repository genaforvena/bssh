#!/bin/sh
# Row 7.5: a network is found by name or file name from any directory.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
bin=$(mktemp -d)
trap 'rm -rf "$bin"' EXIT
(cd "$root" && CGO_ENABLED=0 go build -o "$bin/bssh" ./cmd/bssh)
mkdir "$bin/config" "$bin/elsewhere"
printf 'alpha local\n' >"$bin/config/home.net"
printf 'echo opened\n' >"$bin/elsewhere/s.sh"
cd "$bin/elsewhere"
for name in home home.net; do
	out=$(BSSH_CONFIG_DIR="$bin/config" "$bin/bssh" "$name" s.sh)
	[ "$out" = opened ] || { echo "row 7.5: bssh $name: $out" >&2; exit 1; }
done
# join resolves the name too: it gets past loading the file, whatever happens next.
out=$(BSSH_CONFIG_DIR="$bin/config" "$bin/bssh" join nosuch 2>&1) && exit 1
case $out in *"known networks: home"*) ;; *) echo "row 7.5: $out" >&2; exit 1 ;; esac
echo "PASS row 7.5"
