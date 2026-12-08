#!/bin/sh
# Install bssh from the last commit (not the working tree) into ~/.local/bin, so the owner and the
# minds use the same program. Rebuilds only when the commit changed. Exit 0 installed or current,
# 2 the commit does not build, 3 undecidable.
set -u
repo=$(cd "$(dirname "$0")/.." && pwd)
bin=${BSSH_INSTALL_DIR:-$HOME/.local/bin}
head=$(git -C "$repo" rev-parse HEAD) || exit 3
if [ -x "$bin/bssh" ] && [ "$(cat "$bin/.bssh.commit" 2>/dev/null)" = "$head" ]; then
	echo "installed bssh is current: $head"
	exit 0
fi
tmp=$(mktemp -d) || exit 3
trap 'rm -rf "$tmp"' EXIT
git -C "$repo" archive "$head" | tar -x -C "$tmp" || exit 3
mkdir -p "$bin"
(cd "$tmp" && GOTOOLCHAIN=auto CGO_ENABLED=0 go build -o "$bin/.bssh.new" ./cmd/bssh) || { echo "commit $head does not build"; exit 2; }
mv -f "$bin/.bssh.new" "$bin/bssh"
echo "$head" > "$bin/.bssh.commit"
echo "installed bssh $head in $bin"
