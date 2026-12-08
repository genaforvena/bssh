#!/bin/sh
# Quality gate. Exit 0 GREEN, 2 RED, 3 UNKNOWN (no Go toolchain: never reported green).
set -u
cd "$(dirname "$0")/.." || exit 3
command -v go >/dev/null 2>&1 || { echo "UNKNOWN: go not found"; exit 3; }
export GOTOOLCHAIN=auto GOFLAGS=-p=2
red=0
unformatted=$(gofmt -l . 2>&1) || red=2
[ -z "$unformatted" ] || { echo "FAIL gofmt: $unformatted"; red=2; }
go vet ./... || { echo "FAIL vet"; red=2; }
go test ./... || { echo "FAIL test"; red=2; }
[ "$red" = 0 ] && echo "GATE GREEN" || echo "GATE RED"
exit $red
