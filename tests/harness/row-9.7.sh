#!/bin/sh
# Row 9.7: the installed program is the newest commit with a passing CI run, never a newer one; the
# previous copy stays as bssh.prev; the `installed` signal says which commit and whether CI passed.
#
#   tests/harness/row-9.7.sh
#
# No containers: tools/install.sh is run against a scratch clone of this checkout, with a fake CI
# source (BSSH_CI_RUNS) that stands in for `gh run list`, printing "<sha> <conclusion>" newest first.
# The real GitHub is never asked.
#
#   1. HEAD has no passing run, HEAD~1 has one: installs HEAD~1, not HEAD.
#   2. Installing again the same commit rebuilds nothing and keeps bssh.prev.
#   3. A newer commit passes CI: installs it and the old copy becomes bssh.prev.
#   4. No passing run at all: exits 3 (undecidable) and installs nothing.
#   5. The run list is out of order (an old passing run after a newer one):
#      still installs the newest passing commit, not the last line read.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
# The checkout may be shallow (CI clones a few commits) and a clone of a
# shallow repo stays shallow, so history is fetched from its origin: the
# script walks HEAD's history and the test needs HEAD~2.
# The working tree's script is what is being tested, not the last committed one.
repo=$work/repo
git clone -q "$root" "$repo"
if [ -f "$root/.git/shallow" ]; then
	git -C "$repo" fetch -q --unshallow "$(git -C "$root" remote get-url origin)"
fi
git -C "$repo" log --oneline -3 >/dev/null || fail "the clone has no HEAD~2 to test with"
cp "$root/tools/install.sh" "$repo/tools/install.sh"
bin=$work/bin
fake=$work/ci-runs
fail() { echo "FAIL: $*" >&2; exit 1; }

# ci_runs writes the fake CI answer: every argument is one "<sha> <conclusion>" line.
ci_runs() {
	{
		echo '#!/bin/sh'
		for line in "$@"; do
			echo "echo '$line'"
		done
	} > "$fake"
	chmod +x "$fake"
}

head=$(git -C "$repo" rev-parse HEAD)
prev=$(git -C "$repo" rev-parse HEAD~1)

# 1. HEAD's CI has not passed, HEAD~1's has.
ci_runs "$head pending" "$prev success"
out=$(BSSH_CI_RUNS=$fake BSSH_INSTALL_DIR=$bin "$repo/tools/install.sh") || fail "install failed: $out"
echo "$out" | grep -q "$prev" || fail "did not name the CI-passing commit: $out"
[ "$(cat "$bin/.bssh.commit")" = "$prev" ] || fail "installed $(cat "$bin/.bssh.commit"), want $prev"
[ -x "$bin/bssh" ] || fail "no bssh installed"
cp "$bin/bssh" "$work/first"

# 2. Same commit again: no rebuild, no new bssh.prev.
out=$(BSSH_CI_RUNS=$fake BSSH_INSTALL_DIR=$bin "$repo/tools/install.sh") || fail "second install failed: $out"
[ ! -e "$bin/bssh.prev" ] || fail "bssh.prev appeared without a newer install"
cmp -s "$bin/bssh" "$work/first" || fail "bssh changed on a no-op install"

# 3. HEAD's CI now passes: HEAD is installed and the previous copy is kept.
ci_runs "$head success" "$prev success"
out=$(BSSH_CI_RUNS=$fake BSSH_INSTALL_DIR=$bin "$repo/tools/install.sh") || fail "third install failed: $out"
[ "$(cat "$bin/.bssh.commit")" = "$head" ] || fail "installed $(cat "$bin/.bssh.commit"), want $head"
[ -x "$bin/bssh.prev" ] || fail "the previous copy was not kept as bssh.prev"
cmp -s "$bin/bssh.prev" "$work/first" || fail "bssh.prev is not the previous copy"

# 4. No passing run: undecidable, nothing changes.
ci_runs "$head failure"
if BSSH_CI_RUNS=$fake BSSH_INSTALL_DIR=$bin "$repo/tools/install.sh" > "$work/out"; then
	fail "install succeeded without a passing CI run"
else
	[ $? -eq 3 ] || fail "exit was not 3: $(cat "$work/out")"
fi
# 5. Older passing run listed last: the newest passing commit wins, by history.
older=$(git -C "$repo" rev-parse HEAD~2)
ci_runs "$older success" "$prev success"
out=$(BSSH_CI_RUNS=$fake BSSH_INSTALL_DIR=$bin "$repo/tools/install.sh") || fail "fifth install failed: $out"
[ "$(cat "$bin/.bssh.commit")" = "$prev" ] || fail "out-of-order runs installed $(cat "$bin/.bssh.commit"), want $prev"

echo "row 9.7 PASS"
