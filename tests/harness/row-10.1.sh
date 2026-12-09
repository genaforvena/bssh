#!/bin/sh
# Row 10.1: the network file accepts `NAME DEST light` and `NAME adb:SERIAL`;
# `bssh show` marks them light and says whether each answers; a bad serial or
# destination is explained.
#
#   tests/harness/row-10.1.sh
#
# One throwaway container as an ordinary user (mesh, HOME=/home/mesh), no
# network: this row is about what bssh reads and prints. An adb stand-in on
# PATH answers for one serial and refuses another, as a laptop with one phone
# plugged in would:
#
#   - `bssh show home` lists alpha (local), router (light, ssh, never joined)
#     and phone (light, adb, answers), and does not hang on the unreachable
#     router;
#   - a phone whose adb refuses it is said not to answer, with adb's reason;
#   - the file's bad lines (a bad serial, an option as destination, a wrong
#     third word, a light local machine) are refused, naming the line, and a
#     bad serial says to use adb:SERIAL.
#
# The names are examples; no real device or network is used.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-10.1-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c 'apk add --no-cache openssh-client >/dev/null; adduser -D mesh'
docker exec -i "$node" sh -s <<'SETUP'
mkdir -p /home/mesh/.config/bssh /home/mesh/bin
cat > /home/mesh/bin/adb <<'EOF'
#!/bin/sh
# adb -s SERIAL get-state
[ "$1" = -s ] || { echo "stand-in: want -s SERIAL" >&2; exit 2; }
[ "$2" = good ] || { echo "error: device $2 not found" >&2; exit 1; }
echo device
EOF
chmod +x /home/mesh/bin/adb
printf 'alpha local\nrouter 192.0.2.1 light\nphone adb:good\n' > /home/mesh/.config/bssh/home.net
chown -R mesh: /home/mesh
SETUP
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 10.1: $*" >&2; exit 1; }
run() { docker exec -u mesh -e HOME=/home/mesh -e PATH=/home/mesh/bin:/usr/local/bin:/usr/bin:/bin "$node" "$@"; }

out=$(timeout 40 docker exec -u mesh -e HOME=/home/mesh -e PATH=/home/mesh/bin:/usr/local/bin:/usr/bin:/bin \
	"$node" /bssh show home 2>&1) || fail "bssh show home failed: $out"
echo "$out"
echo "$out" | grep -q "1. alpha (local" || fail "alpha is not shown as local: $out"
echo "$out" | grep -q "2. router (light, ssh 192.0.2.1, read-only; unreachable, never joined)" ||
	fail "router is not shown as light and unreachable: $out"
echo "$out" | grep -q "3. phone (light, adb good, read-only; answers (device), never joined)" ||
	fail "phone is not shown as light, adb and answering: $out"

# One adb serial that refuses: its own reason is shown, not just "unreachable".
run sh -c 'printf "alpha local\nphone adb:bad\n" > /home/mesh/.config/bssh/bad.net'
out=$(run /bssh show bad 2>&1) || fail "bssh show bad failed: $out"
echo "$out" | grep -q "does not answer: adb bad: error: device bad not found" ||
	fail "a refusing adb is not explained: $out"

for line in "phone adb:" "router -oProxyCommand=x" "router 192.0.2.1 heavy" "alpha local light"; do
	run sh -c "printf 'alpha local\n$line\n' > /home/mesh/.config/bssh/err.net"
	if out=$(run /bssh show err 2>&1); then
		fail "bssh accepted the line $line: $out"
	fi
	echo "$out" | grep -q "err.net:2:" || fail "the error for $line does not name the line: $out"
done
run sh -c 'printf "alpha local\nphone adb:\n" > /home/mesh/.config/bssh/err.net'
out=$(run /bssh show err 2>&1) || :
echo "$out" | grep -q "adb:SERIAL" || fail "a bad serial does not say what to type: $out"

# A device that answers only after 35 s: `bssh show` bounds each adb ask at
# 20 s. The stall is `exec sleep`, so the bound can kill it: a shell wrapping
# a sleep would wait for the sleep to end, as a real adb daemon might.
run sh -c 'mkdir -p /home/mesh/slow && cat > /home/mesh/slow/adb <<EOF
#!/bin/sh
exec sleep 35
EOF
chmod +x /home/mesh/slow/adb'
run sh -c 'printf "alpha local\nslow adb:x\n" > /home/mesh/.config/bssh/slow.net'
start=$(date +%s)
out=$(run sh -c 'PATH=/home/mesh/slow:$PATH /bssh show slow' 2>&1) || fail "bssh show slow failed: $out"
elapsed=$(( $(date +%s) - start ))
[ "$elapsed" -lt 32 ] || fail "a slow adb was not given up on in 20 s: took ${elapsed}s"
echo "$out" | grep -q "does not answer: adb x" || fail "a slow adb is not explained: $out"

# Each member gets its own 20 s: a member that answers is reported as
# answering even when it follows one that hangs. A shared deadline would
# report the second member as not answering without ever asking its adb,
# so this check fails on a shared context and passes on a per-member one.
run sh -c 'mkdir -p /home/mesh/split && cat > /home/mesh/split/adb <<EOF
#!/bin/sh
# adb -s SERIAL get-state: only serial x stalls.
[ "\$2" = x ] && exec sleep 35
echo device
EOF
chmod +x /home/mesh/split/adb'
run sh -c 'printf "alpha local\nslow adb:x\nphone adb:good\n" > /home/mesh/.config/bssh/two.net'
start=$(date +%s)
out=$(run sh -c 'PATH=/home/mesh/split:$PATH /bssh show two' 2>&1) || fail "bssh show two failed: $out"
elapsed=$(( $(date +%s) - start ))
[ "$elapsed" -lt 32 ] || fail "a slow member after another was not bounded: took ${elapsed}s"
echo "$out" | grep -q "2. slow (light, adb x, read-only; does not answer: adb x" ||
	fail "the slow member is not explained: $out"
echo "$out" | grep -q "3. phone (light, adb good, read-only; answers (device)" ||
	fail "a member after a slow one was not asked on its own: $out"
