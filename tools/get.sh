#!/bin/sh
# One-line installer, published with each release as install.sh.
#   Linux (the host that holds your networks):   curl -fsSL URL/install.sh | sh
#       add  -s -- --auto   to also keep it current with a daily user timer
#   Any other computer (a Mac, a second Linux box): curl -fsSL URL/install.sh | sh -s -- --client HOST
#       HOST is the ssh name of the Linux host; the launcher runs that host's bssh, so it never goes stale.
# Files are checked against the release's SHA256SUMS. Installs into ~/.local/bin (BSSH_INSTALL_DIR).
set -eu
base=${BSSH_BASE:-https://github.com/genaforvena/bssh/releases/latest/download}
bin=${BSSH_INSTALL_DIR:-$HOME/.local/bin}
mode=host auto= client_host=
while [ $# -gt 0 ]; do
	case $1 in
	--client) [ $# -ge 2 ] || { echo "install: --client needs the host's ssh name" >&2; exit 2; }; mode=client; client_host=$2; shift 2 ;;
	--auto) auto=1; shift ;;
	*) echo "usage: install.sh [--client HOST] [--auto]" >&2; exit 2 ;;
	esac
done
os=$(uname -s)
if [ "$mode" = host ] && [ "$os" != Linux ]; then
	echo "install: bssh itself runs on Linux (it needs sshfs). On this computer install the launcher:" >&2
	echo "  curl -fsSL $base/install.sh | sh -s -- --client YOURHOST" >&2
	exit 2
fi
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
get() { curl -fsSL "$base/$1" -o "$tmp/$1" || { echo "install: cannot download $1 from $base" >&2; exit 3; }; }
sum() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }
check() { want=$(awk -v f="$1" '$2 == f {print $1}' "$tmp/SHA256SUMS"); [ -n "$want" ] && [ "$want" = "$(sum "$tmp/$1")" ] || { echo "install: checksum of $1 does not match the release" >&2; exit 3; }; }
get SHA256SUMS
mkdir -p "$bin"
if [ "$mode" = client ]; then
	get bssh-client.sh; check bssh-client.sh
	install -m 755 "$tmp/bssh-client.sh" "$bin/bssh"
	mkdir -p "$HOME/.config/bssh"; printf '%s\n' "$client_host" > "$HOME/.config/bssh/host"
	echo "installed the bssh launcher in $bin (host: $client_host)"
else
	case $(uname -m) in x86_64|amd64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; *) echo "install: no build for $(uname -m)" >&2; exit 2 ;; esac
	get "bssh-linux-$arch.tar.gz"; check "bssh-linux-$arch.tar.gz"
	tar -xzf "$tmp/bssh-linux-$arch.tar.gz" -C "$tmp"
	install -m 755 "$tmp/bssh" "$bin/bssh"
	echo "installed bssh in $bin"
	command -v sshfs >/dev/null 2>&1 || echo "note: bssh needs sshfs on Linux members: sudo apt install sshfs"
	if [ -n "$auto" ]; then
		u=$HOME/.config/systemd/user; mkdir -p "$u"
		printf '[Unit]\nDescription=Update bssh\n[Service]\nType=oneshot\nExecStart=/bin/sh -c "curl -fsSL %s/install.sh | sh"\n' "$base" > "$u/bssh-update.service"
		printf '[Unit]\nDescription=Update bssh daily\n[Timer]\nOnBootSec=5min\nOnUnitActiveSec=1d\n[Install]\nWantedBy=timers.target\n' > "$u/bssh-update.timer"
		systemctl --user daemon-reload && systemctl --user enable --now bssh-update.timer >/dev/null 2>&1 && echo "updates: daily (bssh-update.timer)"
	fi
fi
case ":$PATH:" in *":$bin:"*) ;; *) echo "add to your shell profile:  export PATH=\"$bin:\$PATH\"" ;; esac
