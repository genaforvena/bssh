#!/bin/sh
# Publish the installed commit (the newest one whose CI passed, see install.sh) as the rolling GitHub
# release "latest": Linux binaries, the launchers for other computers, checksums. Does nothing when the
# release already is that commit (its notes name it, written only after the uploads). Exit 0 published or
# current, 2 refused (a private name in a binary) or main has been ahead of the release for more than
# BSSH_RELEASE_MAX_LAG seconds (CI red, install failing), 3 cannot decide (no installed commit, gh missing).
set -u
repo=$(cd "$(dirname "$0")/.." && pwd)
bin=${BSSH_INSTALL_DIR:-$HOME/.local/bin}
sha=$(cat "$bin/.bssh.commit" 2>/dev/null) || { echo "release UNKNOWN: nothing installed"; exit 3; }
command -v gh >/dev/null 2>&1 || { echo "release UNKNOWN: gh missing"; exit 3; }
slug=$(git -C "$repo" remote get-url origin | sed 's#.*github.com[:/]##; s#\.git$##')
have=$(git -C "$repo" ls-remote origin refs/tags/latest 2>/dev/null | cut -f1)
# the last line out: the release is at $sha; say whether main has left it behind
done_at() {
	head=$(git -C "$repo" ls-remote origin refs/heads/main | cut -f1)
	oldest=$(git -C "$repo" log --format=%ct "$sha..${head:-$sha}" 2>/dev/null | tail -1)
	if [ -n "$oldest" ] && [ $(($(date +%s) - oldest)) -gt "${BSSH_RELEASE_MAX_LAG:-21600}" ]; then
		echo "release RED: latest is $sha, behind main for $((($(date +%s) - oldest) / 3600)) h"
		exit 2
	fi
	echo "release latest is $sha"
	exit 0
}
# a rolling tag points at a commit: peel nothing, the tag is lightweight
if [ "$have" = "$sha" ] && gh release view latest -R "$slug" --json body -q .body 2>/dev/null | grep -q "$sha"; then
	done_at
fi
tmp=$(mktemp -d) || exit 3
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/src" && git -C "$repo" archive "$sha" | tar -x -C "$tmp/src" || exit 3
out="$tmp/out"; mkdir "$out"
for arch in amd64 arm64; do
	(cd "$tmp/src" && GOTOOLCHAIN=auto CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "$tmp/bssh" ./cmd/bssh) || { echo "release: $sha does not build for $arch"; exit 2; }
	tar -C "$tmp" -czf "$out/bssh-linux-$arch.tar.gz" bssh && rm "$tmp/bssh"
done
[ -f "$tmp/src/tools/client/bssh" ] && cp "$tmp/src/tools/client/bssh" "$out/bssh-client.sh"
[ -f "$tmp/src/tools/client/bssh.ps1" ] && cp "$tmp/src/tools/client/bssh.ps1" "$out/bssh.ps1"
[ -f "$tmp/src/tools/get.sh" ] && cp "$tmp/src/tools/get.sh" "$out/install.sh"
[ -f "$tmp/src/tools/get.ps1" ] && cp "$tmp/src/tools/get.ps1" "$out/install.ps1"
names=${BSSH_PRIVATE_NAMES:-$repo/.mishe-tauftauf/operator/private-names}
if [ -f "$names" ]; then
	for f in "$out"/*; do
		case $f in *.tar.gz) tar -xzOf "$f" ;; *) cat "$f" ;; esac | grep -aiwF -f "$names" >/dev/null && { echo "release refused: a private name is in $(basename "$f")"; exit 2; }
	done
fi
(cd "$out" && sha256sum * > SHA256SUMS)
subject=$(git -C "$repo" log -1 --format=%s "$sha")
notes="Newest commit on main whose CI passed: ${sha}
${subject}

Linux: unpack the tarball for your CPU and put \`bssh\` on your PATH, or build it with \`tools/install.sh\`.
One line: \`curl -fsSL https://github.com/$slug/releases/latest/download/install.sh | sh\` (Linux), \`... | sh -s -- --client HOST\` (Mac), install.ps1 (Windows): see docs/other-computers.md.
Other computers (Mac, Windows): \`bssh-client.sh\` / \`bssh.ps1\` run bssh on the host that holds your networks over ssh, so they never go out of date.
What is tested, row by row: docs/acceptance.md at this commit. Updated automatically; the tag \`latest\` moves with each CI-passed commit."
git -C "$repo" tag -f latest "$sha" >/dev/null && git -C "$repo" push -q -f origin refs/tags/latest || { echo "release: cannot push the tag"; exit 3; }
# upload first, notes last: the commit in the notes is what says the release is complete
gh release view latest -R "$slug" >/dev/null 2>&1 ||
	gh release create latest -R "$slug" --verify-tag --title "bssh latest" --notes "Publishing." >/dev/null || exit 3
gh release upload latest -R "$slug" --clobber "$out"/* >/dev/null || exit 3
gh release edit latest -R "$slug" --notes "$notes" --title "bssh latest" >/dev/null || exit 3
done_at
