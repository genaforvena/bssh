#!/bin/sh
# pre-commit hook: run the gate when the commit touches code or the gate's own configuration.
root=$(git rev-parse --show-toplevel) || exit 0
git diff --cached --name-only | grep -Eq '\.(go|sh|py)$|(^|/)go\.(mod|sum)$|^\.golangci\.yml$' || exit 0
exec "$root/tools/gate.sh"
