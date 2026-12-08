#!/bin/sh
# pre-commit hook: run the gate when the commit touches Go files.
root=$(git rev-parse --show-toplevel) || exit 0
git diff --cached --name-only | grep -Eq '\.go$|(^|/)go\.(mod|sum)$' || exit 0
exec "$root/tools/gate.sh"
