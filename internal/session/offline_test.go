package session

import (
	"bytes"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

// TestOfflineNoticeOnlyWhenTouched: an offline member is named once, and only
// when a path under it (or a program on it) is used: a command that never
// mentions it stays quiet. Before this, every session with a sleeping member
// started with "bssh: beta is offline", even for a mistyped local path.
func TestOfflineNoticeOnlyWhenTouched(t *testing.T) {
	var errOut bytes.Buffer
	s := &session{
		net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
			{Name: "alpha"}, {Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH},
		}},
		opts:    Options{Err: &errOut},
		offline: map[string]bool{"beta": true},
	}
	if off := s.offlineMember("/nosuch/etc/hostname"); off != nil {
		t.Fatalf("a path outside every member is offline: %v", off)
	}
	if errOut.Len() != 0 {
		t.Fatalf("an untouched offline member was named: %q", errOut.String())
	}
	off := s.offlineMember("/beta/etc/hostname")
	if off == nil || off.Error() != "beta is offline" {
		t.Fatalf("a path under the offline member = %v, want beta is offline", off)
	}
	if errOut.String() != "bssh: beta is offline\n" {
		t.Fatalf("first touch printed %q", errOut.String())
	}
	_ = s.offlineMember("/beta/other")
	if strings.Count(errOut.String(), "beta is offline") != 1 {
		t.Fatalf("the member was named more than once: %q", errOut.String())
	}
}

// TestOfflineHintStillFails: the exec hint keeps failing a program under the
// offline member, and names it only once across the shell's calls.
func TestOfflineHintStillFails(t *testing.T) {
	var errOut bytes.Buffer
	s := &session{
		net:     &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH}}},
		opts:    Options{Err: &errOut},
		offline: map[string]bool{"beta": true},
	}
	for _, args := range [][]string{{"cat", "/beta/x"}, {"cat", "/beta/y"}} {
		if hint := s.offlineHint(args...); hint != "beta is offline" {
			t.Fatalf("offlineHint(%v) = %q", args, hint)
		}
	}
	if got := strings.Count(errOut.String(), "bssh: beta is offline\n"); got != 1 {
		t.Fatalf("the member was named %d times, want once: %q", got, errOut.String())
	}
}
