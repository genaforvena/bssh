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
# A wake refuses join outright (BSSH_NO_JOIN=1), which proves nothing about the
# name, so the check runs as the owner would: that guard unset.
out=$(env -u BSSH_NO_JOIN BSSH_CONFIG_DIR="$bin/config" "$bin/bssh" join nosuch 2>&1) && exit 1
# #1051: a bare name that is no network is read as a machine, so the line leads
# with that reading, names home, and lists its machines.
case $out in *"no machine nosuch in home"*) ;; *) echo "row 7.5: $out" >&2; exit 1 ;; esac
echo "PASS row 7.5"
