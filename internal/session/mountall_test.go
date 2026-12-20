package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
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
		log := filepath.Join(t.TempDir(), "beta.log")
		// What the holder writes when its sshfs never mounted: the reason,
		// then the end marker.
		if err := os.WriteFile(log, []byte("fusermount3: mount failed: Operation not permitted\nbssh: mount ended\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return &sharedMount{point: point, log: log}, nil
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
	// The holder's reason is carried, without its end marker: the member
	// answered, it was the mount that failed, and "offline" alone would
	// blame the machine (#1075: the log said exactly this FUSE refusal).
	if got := s.offlineMember("/tmp/x"); got == nil || got.Error() != "tmp is offline (fusermount3: mount failed: Operation not permitted)" {
		t.Fatalf("a path under a failed mount = %v, want the mount's reason", got)
	}
	// A mount that never appeared is not announced (#1003): the line would
	// name a member the command never mentioned, and the member is left out.
	if strings.Contains(errb.String(), "mounting beta:/ at /tmp") {
		t.Fatalf("a failed mount is announced:\n%s", errb.String())
	}
	// One line for one failure: a COMMAND run says "<name> is offline" in the
	// error of the path that touches it, not also at mount time (#998).
	if strings.Contains(errb.String(), "bssh: tmp is offline") {
		t.Fatalf("the member is named at mount time, before anything touched it:\n%s", errb.String())
	}
}

// TestMountFailReasonReachesTheCommandsLine: the reason a mount never
// appeared is on the line the command itself prints for an offline member
// (`bssh: ls: <name> is offline (fusermount3: ...)`), not only on the path
// error offlineMember returns: that line is what the owner reads (#1075).
func TestMountFailReasonReachesTheCommandsLine(t *testing.T) {
	const reason = "fusermount3: mount failed: Operation not permitted"
	var errOut bytes.Buffer
	s := &session{
		net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
			{Name: "tmp", Host: "beta", Kind: netfile.SSH},
		}},
		opts: Options{
			In: strings.NewReader(""), Command: "ls /tmp",
			Out: io.Discard, Err: &errOut, Log: io.Discard,
		},
		offline:    map[string]bool{"tmp": true},
		offlineWhy: map[string]string{"tmp": reason},
	}
	var status ExitStatus
	if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() == 0 {
		t.Fatalf("Run = %v, want a non-zero exit status", err)
	}
	if want := "bssh: ls: tmp is offline (" + reason + ")\n"; errOut.String() != want {
		t.Fatalf("stderr = %q, want %q", errOut.String(), want)
	}
}

// TestMountAllAnnouncesAMountThatAppeared: the progress line is kept for a
// mount that is really there (#1003 moved it after the wait, it was not
// dropped): one line per member, after it serves.
func TestMountAllAnnouncesAMountThatAppeared(t *testing.T) {
	origMount, origAppeared := mountForTest, mountAppeared
	defer func() { mountForTest, mountAppeared = origMount, origAppeared }()
	mountForTest = func(point string, _ []string) (*sharedMount, error) {
		return &sharedMount{point: point}, nil
	}
	mountAppeared = func(*sharedMount) bool { return true }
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
	if len(s.shared) != 1 {
		t.Fatalf("an appeared mount was not kept: %d shared mounts", len(s.shared))
	}
	if got := strings.Count(errb.String(), "mounting beta:/ at /tmp"); got != 1 {
		t.Fatalf("the mount line appears %d times, want 1:\n%s", got, errb.String())
	}
}
