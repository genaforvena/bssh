package session

import (
	"bytes"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

// TestMountAllLeavesOutAMemberWhoseMountNeverAppears: a forward sshfs that
// never becomes a mount (the member dropped after the start probe, FUSE
// refused) must not leave the session with an announced mount that is an
// empty directory. The member is left out like an unreachable one: its mount
// is dropped, and a path under it says it is offline.
//
// The member is named "tmp" because its mount point is /<name> and the test
// runs as an ordinary user: /tmp is a real directory, and the mount itself is
// stubbed.
func TestMountAllLeavesOutAMemberWhoseMountNeverAppears(t *testing.T) {
	origMount, origAppeared := mountForTest, mountAppeared
	defer func() { mountForTest, mountAppeared = origMount, origAppeared }()
	mountForTest = func(point string, _ []string) (*sharedMount, error) {
		return &sharedMount{point: point}, nil
	}
	mountAppeared = func(m *sharedMount) bool {
		if m.point != "/tmp" {
			t.Errorf("the wait is for %s, not the mount's point", m.point)
		}
		return false
	}
	var errb bytes.Buffer
	s := &session{
		net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
			{Name: "tmp", Host: "beta", Kind: netfile.SSH},
		}},
		opts:    Options{Err: &errb, Log: &errb},
		offline: map[string]bool{},
	}
	if err := s.mountAll(); err != nil {
		t.Fatalf("mountAll = %v\n%s", err, errb.String())
	}
	if !s.offline["tmp"] {
		t.Fatalf("a member whose mount never appeared is not left out: offline=%v", s.offline)
	}
	if len(s.shared) != 0 {
		t.Fatalf("a failed mount was kept: %d shared mounts", len(s.shared))
	}
	if got := s.offlineMember("/tmp/x"); got == nil || got.Error() != "tmp is offline" {
		t.Fatalf("a path under it = %v, want tmp is offline", got)
	}
	if !strings.Contains(errb.String(), "mounting beta:/ at /tmp") {
		t.Fatalf("the attempt is not announced:\n%s", errb.String())
	}
	// One line for one failure: a COMMAND run says "<name> is offline" in the
	// error of the path that touches it, not also at mount time (#998).
	if strings.Contains(errb.String(), "bssh: tmp is offline") {
		t.Fatalf("the member is named at mount time, before anything touched it:\n%s", errb.String())
	}
}
