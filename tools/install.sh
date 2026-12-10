#!/bin/sh
# Install bssh into ~/.local/bin: the newest commit on main whose GitHub Actions run passed, never a
# newer one. The previous copy stays as bssh.prev. Rebuilds only when that commit changed.
# Exit 0 installed or current, 2 that commit does not build, 3 undecidable (no CI answer: the GitHub
# CLI is missing or not logged in, or no commit has a passing run yet). The one line it prints names
# the commit and whether CI passed; it is what the `installed` signal reports.
set -u
repo=$(cd "$(dirname "$0")/.." && pwd)
bin=${BSSH_INSTALL_DIR:-$HOME/.local/bin}
# BSSH_CI_RUNS is a test seam: it prints "<sha> <conclusion>" lines, newest first, standing in for
# `gh run list`. Unset, the real GitHub Actions runs are asked.
ci_runs() {
	if [ -n "${BSSH_CI_RUNS:-}" ]; then
		"$BSSH_CI_RUNS"
		return
	fi
	command -v gh >/dev/null 2>&1 || return 1
	gh run list --workflow CI --limit 100 --json headSha,conclusion,status \
		-q '.[] | select(.status == "completed") | "\(.headSha) \(.conclusion)"' 2>/dev/null
}
head=$(git -C "$repo" rev-parse HEAD) || exit 3
runs=$(ci_runs) || { echo "installed bssh UNKNOWN: cannot ask GitHub for CI runs (gh missing or not logged in)"; exit 3; }
history=$(git -C "$repo" log --format=%H "$head") || exit 3
# The run order is not trusted: a run for an older commit may be listed after a
# newer one. So take every commit in this history whose run passed, then pick
# the newest by position in `git log` (newest first).
passing=
while read -r sha conclusion; do
	[ "$conclusion" = success ] || continue
	if printf '%s\n' "$history" | grep -qx "$sha"; then
		passing="$passing $sha"
	fi
done <<EOF
$runs
EOF
target=
for sha in $history; do
	case " $passing " in
	*" $sha "*)
		target=$sha
		break
		;;
	esac
done
if [ -z "$target" ]; then
	echo "installed bssh UNKNOWN: no commit up to $head has a passing CI run"
	exit 3
fi
echo "installed bssh $target (CI passed)"
if [ -x "$bin/bssh" ] && [ "$(cat "$bin/.bssh.commit" 2>/dev/null)" = "$target" ]; then
	exit 0
fi
tmp=$(mktemp -d) || exit 3
trap 'rm -rf "$tmp"' EXIT
git -C "$repo" archive "$target" | tar -x -C "$tmp" || exit 3
mkdir -p "$bin"
(cd "$tmp" && GOTOOLCHAIN=auto CGO_ENABLED=0 go build -o "$bin/.bssh.new" -ldflags "-X main.buildVersion=$target" ./cmd/bssh) || { echo "commit $target does not build"; exit 2; }
if [ -x "$bin/bssh" ]; then
	mv -f "$bin/bssh" "$bin/bssh.prev"
fi
mv -f "$bin/.bssh.new" "$bin/bssh"
echo "$target" > "$bin/.bssh.commit"
echo "installed bssh $target in $bin"
