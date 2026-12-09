#!/bin/sh
# Row 11.1: every bssh run appends one line to a private usage log: time, who
# ran it, the network, the command words, exit code, duration and the first
# error line. A run that is killed or fails before it starts still leaves its
# line.
#
#   tests/harness/row-11.1.sh
#
# One throwaway container as an ordinary user (mesh, HOME=/home/mesh), no
# network beyond the local machine: this row is about the log, not about
# sessions. The log is $XDG_STATE_HOME/bssh/usage.jsonl (design.md, "Usage
# log").
#
# Checks:
#   - a command run, a script run and `show` each write one line, with the
#     design's fields: net, cmd, rc, ms, who, members;
#   - a run that fails before it starts (an unknown network) leaves its line,
#     with rc 1 and the first error line in err;
#   - a run killed with SIGTERM, SIGHUP or SIGQUIT still leaves one line, with
#     rc 128+n, and the exit status is 128+n.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
(cd "$root" && CGO_ENABLED=0 go build -o "$root/bssh" ./cmd/bssh)
BSSH_BIN=$root/bssh
export BSSH_BIN

image=${BSSH_IMAGE:-alpine:latest}
node=bssh-11.1-$$-$(date +%s)
cleanup() { docker rm -f "$node" >/dev/null 2>&1 || :; }
trap cleanup EXIT HUP INT TERM

docker run -d --name "$node" --memory 512m --cpus 1 "$image" sleep infinity >/dev/null
docker exec "$node" sh -c 'apk add --no-cache jq >/dev/null; adduser -D mesh'
docker exec -i "$node" sh -s <<'SETUP'
mkdir -p /home/mesh/config /home/mesh/state /home/mesh/scripts
printf 'alpha local\n' > /home/mesh/config/home.net
printf 'echo from-the-script\n' > /home/mesh/scripts/hello.sh
chown -R mesh: /home/mesh
SETUP
docker cp "$BSSH_BIN" "$node:/bssh"

fail() { echo "row 11.1: $*" >&2; exit 1; }

# run COMMAND...: run bssh as mesh. It prints the run's output and returns its
# code.
run() {
	docker exec -u mesh -e HOME=/home/mesh -e BSSH_CONFIG_DIR=/home/mesh/config \
		-e XDG_STATE_HOME=/home/mesh/state "$node" "$@"
}

log=/home/mesh/state/bssh/usage.jsonl
lines() { docker exec "$node" sh -c "wc -l < $log 2>/dev/null || echo 0" | tr -d ' '; }
# field N EXPR: the jq expression over the Nth-to-last line.
field() { docker exec "$node" sh -c "tail -n $1 $log | jq -r '$2'"; }
check_line() { # what: the last line is valid JSON with the design's fields
	docker exec "$node" sh -c "tail -n 1 $log | jq -e -s '
		length == 1 and
		(.[0] | keys | sort) == [\"cmd\", \"err\", \"members\", \"ms\", \"net\", \"rc\", \"ts\", \"who\"]
	' >/dev/null" ||
		fail "$1: the last line is not one whole record: $(docker exec "$node" tail -n 1 "$log")"
}

# --- a command run ---------------------------------------------------------
if out=$(run /bssh home true 2>&1); then rc=0; else rc=$?; fi
[ "$rc" = 0 ] || fail "a plain local run failed ($rc): $out"
[ "$(lines)" = 1 ] || fail "one run wrote $(lines) lines"
check_line "a command run"
[ "$(field 1 .cmd)" = "home true" ] || fail "cmd is [$(field 1 .cmd)], want [home true]"
[ "$(field 1 .net)" = "home" ] || fail "net is [$(field 1 .net)], want [home]"
[ "$(field 1 .rc)" = 0 ] || fail "rc is [$(field 1 .rc)], want 0"
[ "$(field 1 '.members | join(",")')" = alpha ] || fail "members is [$(field 1 .members)], want [alpha]"
[ "$(field 1 .who)" = other ] || fail "who is [$(field 1 .who)], want other (no terminal, no unit)"
[ "$(field 1 .err)" = "" ] || fail "err is [$(field 1 .err)], want empty on success"
docker exec "$node" sh -c "tail -n 1 $log | jq -e '.ts | fromdateiso8601' >/dev/null" ||
	fail "ts is not RFC 3339: $(field 1 .ts)"
ms=$(field 1 .ms)
[ "$ms" -ge 0 ] 2>/dev/null || fail "ms is [$(field 1 .ms)], want a duration in milliseconds"

# --- a script run and show -------------------------------------------------
run /bssh home /home/mesh/scripts/hello.sh >/dev/null 2>&1 || fail "a script run failed"
[ "$(lines)" = 2 ] || fail "a script run did not write one line"
[ "$(field 1 .cmd)" = "home /home/mesh/scripts/hello.sh" ] ||
	fail "a script run's cmd is [$(field 1 .cmd)]"
run /bssh show home >/dev/null 2>&1 || fail "show failed"
[ "$(lines)" = 3 ] || fail "show did not write one line"
[ "$(field 1 .cmd)" = "show home" ] || fail "show's cmd is [$(field 1 .cmd)]"

# --- a run that fails before it starts -------------------------------------
if out=$(run /bssh nosuchnet true 2>&1); then rc=0; else rc=$?; fi
[ "$rc" = 1 ] || fail "an unknown network exited $rc, want 1"
[ "$(lines)" = 4 ] || fail "a failed start did not write one line"
[ "$(field 1 .rc)" = 1 ] || fail "a failed start's rc is [$(field 1 .rc)], want 1"
case $(field 1 .err) in
bssh:*) ;;
*) fail "a failed start's err is [$(field 1 .err)], want the first bssh error line" ;;
esac

# --- a run killed by a signal still leaves its line ------------------------
for pair in TERM:15 HUP:1 QUIT:3; do
	before=$(lines)
	rc=0
	sig=${pair%:*} want=$((128 + ${pair#*:}))
	docker exec -u mesh -e HOME=/home/mesh -e BSSH_CONFIG_DIR=/home/mesh/config \
		-e XDG_STATE_HOME=/home/mesh/state "$node" \
		sh -c "/bssh home sleep 30 >/dev/null 2>&1 & p=\$!; sleep 1; kill -$sig \$p; wait \$p" || rc=$?
	[ "$rc" = "$want" ] || fail "a SIG$sig run exited $rc, want $want"
	[ "$(lines)" = "$((before + 1))" ] || fail "a SIG$sig run did not write one line"
	[ "$(field 1 .rc)" = "$want" ] || fail "a SIG$sig run's rc is [$(field 1 .rc)], want $want"
	check_line "a SIG$sig run"
done

echo "PASS row 11.1: every run wrote one private line; a failed start and a killed run kept theirs"
