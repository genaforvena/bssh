#!/bin/sh
# pre-commit hook: run the gate when the commit touches code or the gate's own configuration.
root=$(git rev-parse --show-toplevel) || exit 0
# The repository is public. A local, uncommitted list of names that must never appear in it:
names=$root/.mishe-tauftauf/operator/private-names
if [ -s "$names" ] && git diff --cached -U0 | grep '^+' | grep -qiwFf "$names"; then
	echo "pre-commit: a private host or user name is in this commit; use example names (alpha, beta)" >&2
	git diff --cached -U0 | grep '^+' | grep -iwFf "$names" | head -5 >&2
	exit 1
fi
git diff --cached --name-only | grep -Eq '\.(go|sh|py)$|(^|/)go\.(mod|sum)$|^\.golangci\.yml$' || exit 0
exec "$root/tools/gate.sh"
