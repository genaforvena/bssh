#!/bin/sh
# Install the pinned linters into $BSSH_TOOLS (default ~/.cache/bssh-tools). Used locally and by CI,
# so both run the same versions. Downloads are verified against the checksums below.
set -eu
dir=${BSSH_TOOLS:-$HOME/.cache/bssh-tools}
mkdir -p "$dir"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fetch() { # url sha256 file
	curl -fsSL -o "$tmp/$3" "$1"
	echo "$2  $tmp/$3" | sha256sum -c --quiet
}
fetch https://github.com/koalaman/shellcheck/releases/download/v0.12.0/shellcheck-v0.12.0.linux.x86_64.tar.xz \
	28827970d4166f58329182a0593f506ea54b40e34f18414ff43392baff9dc754 sc.tar.xz
fetch https://github.com/astral-sh/ruff/releases/download/0.17.6/ruff-x86_64-unknown-linux-gnu.tar.gz \
	94b33791f48cd54ab35ad673a443a5c001d3e6d87effeaba9899070b700d45f3 ruff.tar.gz
tar -xJf "$tmp/sc.tar.xz" -C "$tmp"
tar -xzf "$tmp/ruff.tar.gz" -C "$tmp"
cp "$tmp/shellcheck-v0.12.0/shellcheck" "$tmp/ruff-x86_64-unknown-linux-gnu/ruff" "$dir/"
export GOTOOLCHAIN=auto GOBIN="$dir"
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0
go install golang.org/x/vuln/cmd/govulncheck@v1.10.0
echo "linters installed in $dir"
