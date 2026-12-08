#!/bin/sh
# Row 7.7: words after the network name are a command line, unless the first is a script file.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
(cd "$root" && CGO_ENABLED=0 go build -o "$tmp/bssh" ./cmd/bssh)
mkdir "$tmp/config"
printf 'alpha local\n' >"$tmp/config/home.net"
printf 'echo from-script "$1"\n' >"$tmp/s.sh"
export BSSH_CONFIG_DIR="$tmp/config"
cd "$tmp"
[ "$(./bssh home echo a b)" = "a b" ]
[ "$(./bssh home 'echo one; echo two' | tr '\n' ' ')" = "one two " ]
[ "$(echo piped | ./bssh home cat)" = piped ]
[ "$(./bssh home s.sh x)" = "from-script x" ]
status=0
./bssh home exit 7 || status=$?
[ "$status" = 7 ]
echo "PASS row 7.7"
