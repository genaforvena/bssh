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
// member's name is named as a leftover, with how to clear it -- but only when
// it is the user's own: join makes the mount point as the user, so a leftover
// of an earlier session is the user's, while /home or /tmp at a member's name
// are the system's, and the old line offered `rm -rf /home` (with sudo!) for
// them. A mount, a link, an empty directory and a missing path are not named.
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
	if !strings.Contains(got, "leftover directory") || !strings.Contains(got, "rm -rf /leftover") {
		t.Errorf("leftoverPoint for the user's plain directory = %q, want it named with the removal", got)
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
	// mount point as the user who ran it, so only your own is a leftover you
	// may clear. / is root's, and the old line offered `rm -rf /` (with sudo)
	// for a member named after it.
	other := os.Geteuid() + 1
	if got := leftoverAs(root, "leftover", other); got != "" {
		t.Errorf("leftoverAs for another user = %q, want nothing", got)
	}
	// Root owns every directory, /home included: as root the removal is not
	// offered, since ownership no longer tells a leftover from a system one.
	if got := leftoverAs(root, "leftover", 0); strings.Contains(got, "rm -rf") {
		t.Errorf("as root the line offers a removal: %q", got)
	}
}

// TestOfflineLineNamesALeftover: `cd /alpha` with alpha offline said only
// "alpha is offline", while /alpha was a plain directory serving old files.
// The line names the leftover too, once, for cd (stat) and for a program.
func TestOfflineLineNamesALeftover(t *testing.T) {
	orig := leftoverAt
	leftoverAt = func(name string) string {
		if name == "alpha" {
			return "/alpha is a leftover directory, not alpha's mount: a plain shell there reads old files as alpha's; remove it (rm -rf /alpha), or start a session, which mounts alpha over it"
		}
		return ""
	}
	defer func() { leftoverAt = orig }()
	s := &session{offline: map[string]bool{"alpha": true}, net: &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha", Host: "192.0.2.1", Kind: netfile.SSH}}}}
	off := s.offlineMember("/alpha/old/file")
	if off == nil {
		t.Fatal("a path under an offline member is not reported")
	}
	if want := "alpha is offline; /alpha is a leftover directory"; !strings.HasPrefix(off.Error(), want) {
		t.Errorf("offline line = %q, want it to start %q", off.Error(), want)
	}
}
