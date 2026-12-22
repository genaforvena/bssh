package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

// TestLeftoverPointNamesOnlyYourOwnDirectory (DM #1226): /alpha was an
// ordinary directory of the host (an old tmp/ and x), not a mount, so a plain
// shell there served old files as alpha's. A non-empty plain directory at a
// member's name is named as a leftover, with the safe fix -- start a session,
// which mounts over it -- and never a removal: an error line offering
// `rm -rf /alpha` invites a person to paste a destructive command (DM #1252),
// and /home or /tmp at a member's name are the system's, where the old line
// offered `rm -rf /home` (with sudo!). A mount, a link, an empty directory and
// a missing path are not named.
func TestLeftoverPointNamesOnlyYourOwnDirectory(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"leftover/tmp", "empty"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("/", filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	got := leftoverPoint(root, "leftover", false)
	if !strings.Contains(got, "leftover directory") || !strings.Contains(got, "start a session, which mounts leftover over it") {
		t.Errorf("leftoverPoint for the user's plain directory = %q, want it named with the session fix", got)
	}
	if strings.Contains(got, "rm -rf") {
		t.Errorf("leftoverPoint offers a removal: %q", got)
	}
	// An empty directory is the mount point join makes: a session mounts over
	// it and nothing old is served.
	if got := leftoverPoint(root, "empty", false); got != "" {
		t.Errorf("leftoverPoint for join's empty mount point = %q, want nothing", got)
	}
	if got := leftoverPoint(root, "linked", false); got != "" {
		t.Errorf("leftoverPoint for join's own-name link = %q, want nothing", got)
	}
	if got := leftoverPoint(root, "missing", false); got != "" {
		t.Errorf("leftoverPoint for a missing name = %q, want nothing", got)
	}
	// Another user's directory is not a leftover of yours: join makes the
	// mount point as the user who ran it, so only your own is named. / is
	// root's, and /home is the system's, so a member named after either gets
	// no line: the old one offered `rm -rf /` and `rm -rf /home` (with sudo).
	other := os.Geteuid() + 1
	if got := leftoverAs(root, "leftover", other, false); got != "" {
		t.Errorf("leftoverAs for another user = %q, want nothing", got)
	}
	// Root owns every directory, /home included: read as root, the line still
	// never offers a removal (the old one did, for /home).
	if got := leftoverAs(root, "leftover", 0, false); strings.Contains(got, "rm -rf") {
		t.Errorf("leftoverAs as root offers a removal: %q", got)
	}
}

// TestOfflineLineNamesALeftover: `cd /alpha` with alpha offline said only
// "alpha is offline", while /alpha was a plain directory serving old files.
// The line names the leftover too, once, for cd (stat) and for a program,
// with the session fix and no removal to paste (DM #1252).
func TestOfflineLineNamesALeftover(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "alpha", "old"), 0o750); err != nil {
		t.Fatal(err)
	}
	orig := leftoverAt
	leftoverAt = func(name string, unreachable bool) string { return leftoverAs(root, name, os.Geteuid(), unreachable) }
	defer func() { leftoverAt = orig }()
	s := &session{offline: map[string]bool{"alpha": true}, net: &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha", Host: "192.0.2.1", Kind: netfile.SSH}}}}
	off := s.offlineMember("/alpha/old/file")
	if off == nil {
		t.Fatal("a path under an offline member is not reported")
	}
	if want := "alpha is offline; /alpha is a leftover directory"; !strings.HasPrefix(off.Error(), want) {
		t.Errorf("offline line = %q, want it to start %q", off.Error(), want)
	}
	if strings.Contains(off.Error(), "rm -rf") {
		t.Errorf("offline line offers a removal: %q", off.Error())
	}
}

// TestLeftoverOnAnUnreachableMemberDoesNotOfferASession (DM #1257): the line
// said "start a session, which mounts alpha over it" while a session was open
// and alpha did not answer, so the advice could not work. A member that does
// not answer is told why the mount cannot happen, not sent to a session.
func TestLeftoverOnAnUnreachableMemberDoesNotOfferASession(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "alpha", "old"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, unreachable := range []bool{false, true} {
		got := leftoverAs(root, "alpha", os.Geteuid(), unreachable)
		if !strings.Contains(got, "leftover directory") {
			t.Fatalf("unreachable=%v: leftoverAs = %q, want the leftover named", unreachable, got)
		}
		if unreachable {
			if strings.Contains(got, "start a session") {
				t.Errorf("the line sends the reader to a session a down member cannot use: %q", got)
			}
			if want := "alpha does not answer, so it cannot be mounted over it"; !strings.Contains(got, want) {
				t.Errorf("leftoverAs = %q, want it to contain %q", got, want)
			}
			// The old line ended "nothing to do until alpha is up", which
			// read as "do not touch /alpha": what it holds is still served
			// as alpha's, and looking at it is the one thing to do now.
			if strings.Contains(got, "nothing to do") {
				t.Errorf("the line says there is nothing to do while /alpha still serves old files: %q", got)
			}
			if want := "look at what it holds in a plain shell (ls " + filepath.Join(root, "alpha") + ")"; !strings.Contains(got, want) {
				t.Errorf("leftoverAs = %q, want it to name the directory to look at (%q)", got, want)
			}
			// DM #1273: bssh refuses every path under an offline member with
			// this paragraph, so a look it suggests must not be one bssh runs.
			if !strings.Contains(got, "through bssh") {
				t.Errorf("leftoverAs = %q, want it to say the look is not through bssh", got)
			}
			continue
		}
		if want := "start a session, which mounts alpha over it"; !strings.Contains(got, want) {
			t.Errorf("leftoverAs = %q, want it to contain %q", got, want)
		}
	}
}

// TestOfflineStartLineNamesNoLeftover (DM #1270): `bssh home </dev/null` is an
// empty script, and docs/daily-use.md promises it exits 0 printing only the
// one-line offline notice. With a leftover directory at the member's name the
// start line printed the whole leftover paragraph, though the script reads
// nothing there. The paragraph stays where a path is actually touched.
func TestOfflineStartLineNamesNoLeftover(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "alpha", "old"), 0o750); err != nil {
		t.Fatal(err)
	}
	orig := leftoverAt
	leftoverAt = func(name string, unreachable bool) string { return leftoverAs(root, name, os.Geteuid(), unreachable) }
	defer func() { leftoverAt = orig }()
	var errOut strings.Builder
	s := &session{
		net:     &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha", Host: "192.0.2.1", Kind: netfile.SSH}}},
		opts:    Options{Err: &errOut},
		offline: map[string]bool{"alpha": true},
	}
	s.nameOffline()
	if got, want := errOut.String(), "bssh: alpha is offline\n"; got != want {
		t.Fatalf("start of an empty script printed %q, want the one line %q", got, want)
	}
	// A path under the member still says what /alpha really serves.
	if off := s.offlineMember("/alpha/old/file"); off == nil || !strings.Contains(off.Error(), "leftover directory") {
		t.Fatalf("offlineMember(/alpha/old/file) = %v, want the leftover named", off)
	}
}
