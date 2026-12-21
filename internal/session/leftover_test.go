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
	got := leftoverPoint(root, "leftover")
	if !strings.Contains(got, "leftover directory") || !strings.Contains(got, "start a session, which mounts leftover over it") {
		t.Errorf("leftoverPoint for the user's plain directory = %q, want it named with the session fix", got)
	}
	if strings.Contains(got, "rm -rf") {
		t.Errorf("leftoverPoint offers a removal: %q", got)
	}
	// An empty directory is the mount point join makes: a session mounts over
	// it and nothing old is served.
	if got := leftoverPoint(root, "empty"); got != "" {
		t.Errorf("leftoverPoint for join's empty mount point = %q, want nothing", got)
	}
	if got := leftoverPoint(root, "linked"); got != "" {
		t.Errorf("leftoverPoint for join's own-name link = %q, want nothing", got)
	}
	if got := leftoverPoint(root, "missing"); got != "" {
		t.Errorf("leftoverPoint for a missing name = %q, want nothing", got)
	}
	// Another user's directory is not a leftover of yours: join makes the
	// mount point as the user who ran it, so only your own is named. / is
	// root's, and /home is the system's, so a member named after either gets
	// no line: the old one offered `rm -rf /` and `rm -rf /home` (with sudo).
	other := os.Geteuid() + 1
	if got := leftoverAs(root, "leftover", other); got != "" {
		t.Errorf("leftoverAs for another user = %q, want nothing", got)
	}
	// Root owns every directory, /home included: read as root, the line still
	// never offers a removal (the old one did, for /home).
	if got := leftoverAs(root, "leftover", 0); strings.Contains(got, "rm -rf") {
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
	leftoverAt = func(name string) string { return leftoverAs(root, name, os.Geteuid()) }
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
