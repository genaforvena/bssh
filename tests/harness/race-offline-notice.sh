#!/bin/sh
# A race in the offline notice: background jobs of one shell touch an offline
# member at the same time, and session.noteOffline (internal/session/offline.go)
# writes its `noted` map without a lock. Reproduced with `go test -race` against
# a clean copy of HEAD, so it neither needs Docker nor turns the gate red while
# the fix is pending.
#
#   tests/harness/race-offline-notice.sh
#
# Fails while the race is there; passes once noteOffline is guarded.
set -eu
root=$(CDPATH= cd -- "$(dirname "$0")/../.." && pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/bssh-race.XXXXXX")
trap 'rm -rf "$tmp"' EXIT HUP INT TERM
git -C "$root" archive HEAD | tar -x -C "$tmp"
cat > "$tmp/internal/session/offline_race_test.go" <<'EOF'
package session

import (
	"sync"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

type lockedWriter struct {
	mu sync.Mutex
	n  int
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.n += len(p)
	return len(p), nil
}

func TestOfflineNoticeConcurrent(t *testing.T) {
	s := &session{
		net:     &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH}}},
		opts:    Options{Err: &lockedWriter{}},
		offline: map[string]bool{"beta": true},
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// noteOffline is what writes the map: offlineMember only
			// reads it. Calling the reader alone never raced, even with
			// the lock removed.
			if off := s.offlineMember("/beta/x"); off == nil {
				t.Error("a path under the offline member was not offline")
			}
			s.noteOffline("beta")
		}()
	}
	wg.Wait()
}
EOF
if (cd "$tmp" && go test -race -run TestOfflineNoticeConcurrent ./internal/session/); then
	echo "PASS: no race in the offline notice"
	exit 0
fi
echo "race-offline-notice: noteOffline writes the noted map from concurrent goroutines" >&2
exit 1
