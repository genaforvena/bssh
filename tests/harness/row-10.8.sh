#!/bin/sh
# Row 10.8: a light member is mounted lazily, on first access to /<name>.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN
BSSH_DOCKER_ARGS="--device /dev/fuse --cap-add SYS_ADMIN --security-opt apparmor=unconfined"
export BSSH_DOCKER_ARGS

"$root/tests/harness/two-containers.sh" '
set -eu
tmp=$(mktemp -d)
net=$tmp/home.net
printf "alpha local\nbeta %s light\n" "$node2" > "$net"
docker cp "$BSSH_BIN" "$node1:/bssh"
docker cp "$net" "$node1:/home.net"
docker exec "$node1" apk add --no-cache sshfs fuse3 sudo >/dev/null
docker exec "$node1" sh -c "mkdir -p /beta /alpha && chown mesh: /beta &&
	for e in /[!a]*; do ln -sfn \$e /alpha/\$(basename \$e); done"
docker exec "$node2" sh -c "mkdir -p /srv/data && printf hello > /srv/data/f && chown -R mesh: /srv"
# Beta has a login shell that logs every command it is asked to run.
printf "#!/bin/sh\necho \"\$*\" >> /tmp/cmds\nexec /bin/sh \"\$@\"\n" > "$tmp/logsh"
docker cp "$tmp/logsh" "$node2:/usr/local/bin/logsh"
docker exec "$node2" sh -c "
	chmod 755 /usr/local/bin/logsh
	: > /tmp/cmds
	chown mesh: /tmp/cmds
	sed -i \"s|^mesh:.*|mesh:x:1000:1000:mesh:/home/mesh:/usr/local/bin/logsh|\" /etc/passwd"
docker exec "$node1" sh -c "
	mkdir -p /home/mesh/.ssh
	cat > /home/mesh/.ssh/config <<CONF
Host *
	StrictHostKeyChecking no
	UserKnownHostsFile /dev/null
	IdentityFile /home/mesh/.ssh/id_ed25519
	LogLevel ERROR
CONF
	chmod 700 /home/mesh/.ssh
	chown -R mesh: /home/mesh"
# run CMD: one session on alpha, then the commands it ran on beta.
run() {
	docker exec -u mesh -e HOME=/home/mesh -e TERM=dumb "$node1" \
		timeout 90 /bssh /home.net "$1" </dev/null > "$tmp/out" 2>&1 || echo "bssh exited $?"
	docker cp "$node2:/tmp/cmds" "$tmp/cmds" >/dev/null
	cmds=$(wc -l < "$tmp/cmds")
	docker exec -u mesh "$node2" sh -c ": > /tmp/cmds"
}
echo "--- a session that never touches the member"
run "echo ok"
cat "$tmp/out"
[ "$(cat "$tmp/out")" = ok ] || { echo "row 10.8: the untouched session did not print ok" >&2; exit 1; }
case "$(cat "$tmp/out")" in *mounting*) echo "row 10.8: an untouched light member was mounted" >&2; exit 1 ;; esac
[ "$cmds" = 0 ] || { echo "row 10.8: an untouched light member ran $cmds commands on the member:" >&2; cat "$tmp/cmds" >&2; exit 1; }
echo "--- a session that touches the member"
run "cat /beta/srv/data/f; echo; cat /beta/srv/data/f"
cat "$tmp/out"
[ "$(grep -c hello "$tmp/out")" = 2 ] || { echo "row 10.8: touching the light member did not read it twice" >&2; exit 1; }
[ "$(grep -c "mounting beta" "$tmp/out")" = 1 ] || { echo "row 10.8: want one mounting line, got $(grep -c "mounting beta" "$tmp/out")" >&2; exit 1; }
echo "commands on the member: $cmds"
# A bare name in a directory under the member runs there even when PATH has
# no entry under the mount: the member holding the cwd is asked its own PATH
# (eea965a). onlybeta exists only on beta, so running it here proves where it
# ran; outside /beta the name is not found and beta is not dialed for it.
docker exec "$node2" sh -c "printf \"#!/bin/sh\necho beta-ran\n\" > /usr/local/bin/onlybeta && chmod 755 /usr/local/bin/onlybeta"
run "cd /beta && onlybeta"
grep -qx beta-ran "$tmp/out" || { echo "row 10.8: bare onlybeta under /beta printed $(cat "$tmp/out")" >&2; exit 1; }
run "cd /tmp && onlybeta"
grep -q "no command" "$tmp/out" || { echo "row 10.8: onlybeta outside /beta was not refused: $(cat "$tmp/out")" >&2; exit 1; }
'
echo "PASS row 10.8: a light member is mounted only when a command touches it"
