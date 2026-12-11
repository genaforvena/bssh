#!/bin/sh
# Quality gate, run before commits and by CI. Exit 0 GREEN, 2 RED, 3 UNKNOWN (a tool is missing:
# never reported green). Install the linters with tools/lint-install.sh.
set -u
cd "$(dirname "$0")/.." || exit 3
tools=${BSSH_TOOLS:-$HOME/.cache/bssh-tools}
export GOTOOLCHAIN=auto GOFLAGS=-p=2
for tool in go "$tools/golangci-lint" "$tools/shellcheck" "$tools/ruff"; do
	command -v "$tool" >/dev/null 2>&1 || { echo "UNKNOWN: $tool not found (run tools/lint-install.sh)"; exit 3; }
done
red=0
step() { # name command...
	name=$1
	shift
	if "$@"; then echo "ok   $name"; else echo "FAIL $name"; red=2; fi
}
step build go build ./...
step modules go mod tidy -diff
step golangci-lint "$tools/golangci-lint" run ./... # includes vet, staticcheck and formatting
step test go test -race ./...
# tests/corpus cases and known-divergence scripts are inputs compared
# between shells, not scripts to be tidied (divergence repros are
# deliberately invalid shell), and shellquirk is upstream mvdan source
# kept as pinned, not ours.
# shellcheck disable=SC2046
step shellcheck "$tools/shellcheck" -S warning $(git ls-files '*.sh' ':!tests/corpus/cases' ':!tests/corpus/known-divergence' ':!shellquirk')
step ruff "$tools/ruff" check checks
[ "$red" = 0 ] && echo "GATE GREEN" || echo "GATE RED"
exit $red
