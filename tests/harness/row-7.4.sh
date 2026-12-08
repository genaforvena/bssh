#!/bin/sh
# Row 7.4: `bssh join NAME` needs no flags and says what it will create on
# which machine before asking for a password.
#
#   tests/harness/row-7.4.sh
#
# Runs in one throwaway container as an ordinary user (mesh, HOME=/home/mesh)
# with one network, home, holding only the local machine alpha. A fake sudo on
# PATH records the script it is handed and prints a password prompt, so the
# harness can see what join would do without touching / as root:
#
#   - `bssh join home` (no --sudo) must run sudo, since mesh is not root;
#   - the line naming the machine and the paths to create must come before the
#     password prompt;
#   - the privileged script must create /alpha (a link to / for alpha itself).
#
# The real owner's network is never used.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-7.4-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c '
	adduser -D mesh
	mkdir -p /home/mesh/.config/bssh /home/mesh/bin
	printf "alpha local\n" > /home/mesh/.config/bssh/home.net
	cat > /home/mesh/bin/sudo <<"EOF"
#!/bin/sh
echo "PASSWORD?" >&2
for arg in "$@"; do echo "$arg"; done > "$HOME/sudo-script"
exit 0
EOF
	chmod +x /home/mesh/bin/sudo
	chown -R mesh: /home/mesh'
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 7.4: $*" >&2; exit 1; }

out=$(docker exec -u mesh -e HOME=/home/mesh -e PATH="/home/mesh/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin" \
	"$node" /bssh join home 2>&1) || fail "bssh join home failed: $out"

# No flags: as mesh (not root) it must have gone through sudo.
docker exec -u mesh -e HOME=/home/mesh "$node" test -f /home/mesh/sudo-script ||
	fail "join did not run sudo without --sudo: $out"

# What it will create, on which machine, before the password prompt.
echo "$out" | grep -q "alpha" || fail "join does not name the machine alpha: $out"
echo "$out" | grep -q "creating /alpha" || fail "join does not say what it will create: $out"
prompt=$(echo "$out" | grep -n "PASSWORD?" | cut -d: -f1) ||
	fail "the fake sudo was never asked, so nothing to order against: $out"
create=$(echo "$out" | grep -n "creating /alpha" | cut -d: -f1)
[ "$create" -lt "$prompt" ] ||
	fail "join asks for a password before saying what it will create: $out"

# The privileged script itself: alpha's own name is a link to /.
script=$(docker exec -u mesh -e HOME=/home/mesh "$node" cat /home/mesh/sudo-script)
echo "$script" | grep -q "ln -s -- / /alpha" ||
	fail "join does not create /alpha as a link to /: $script"

exit 0
