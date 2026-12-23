package session

import (
	"bytes"
	"context"
	"io"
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
			// The line names a look bssh itself refuses (DM #1273), so it
			// says where that look happens and what is there: the entries
			// of the directory, read from a plain shell on the driver
			// (#1276: a novice asked to look had no way to).
			if want := "from a plain shell on the driver, outside bssh (ls " + filepath.Join(root, "alpha") + ": old/), before deciding anything about it"; !strings.Contains(got, want) {
				t.Errorf("leftoverAs = %q, want it to contain %q", got, want)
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

// TestEntryNamesListsWhatIsThere (#1276): the line for a member that does not
// answer is the only look a reader gets -- bssh refuses every path under it --
// so it names the directory's entries, a directory with a trailing /, at most
// limit of them, then how many were left out.
func TestEntryNamesListsWhatIsThere(t *testing.T) {
	root := t.TempDir()
	for _, p := range []string{"a", "b", "dir/c", "e", "f", "g"} {
		if err := os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, p), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := entryNames(entries, 4), "a, b, dir/, e, and 2 more"; got != want {
		t.Errorf("entryNames = %q, want %q", got, want)
	}
	if got, want := entryNames(entries, 10), "a, b, dir/, e, f, g"; got != want {
		t.Errorf("entryNames under the limit = %q, want %q", got, want)
	}
}

// TestProgramHintNamesALeftoverBriefly (DM #1291): `ls -ld /x /alpha`
// with alpha offline printed only the long leftover paragraph about /alpha --
// nothing about the other operand, which was never run -- and the paragraph is
// repeated for every command that touches the member. The program line names
// the member and the leftover in one sentence, says the look is in a plain
// shell, and leaves the entries and the session advice to the point's own
// note (cd, the start of a shell).
func TestProgramHintNamesALeftoverBriefly(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "alpha", "old"), 0o750); err != nil {
		t.Fatal(err)
	}
	orig := leftoverAt
	leftoverAt = func(name string, unreachable bool) string { return leftoverAs(root, name, os.Geteuid(), unreachable) }
	defer func() { leftoverAt = orig }()
	s := &session{offline: map[string]bool{"alpha": true}, net: &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha", Host: "192.0.2.1", Kind: netfile.SSH}}}}
	if got, want := s.offlineHint("ls", "/tmp", "/alpha"), "alpha is offline; /alpha is a leftover directory, not alpha's mount: look at it from a plain shell on the driver, outside bssh"; got != want {
		t.Errorf("offlineHint = %q, want %q", got, want)
	}
	// The whole note is still the point's, where it is the whole line.
	if off := s.offlineMember("/alpha/old/file"); off == nil || !strings.Contains(off.Error(), "before deciding anything about it") {
		t.Errorf("offlineMember = %v, want the point's whole note", off)
	}
}

// TestRedirectLeftoverIsBrief: `echo hi > /alpha/x` with alpha offline and a
// leftover at /alpha printed the whole point note in the redirect error --
// entries, the "before deciding anything about it" paragraph -- while the
// same path through a program gets one sentence (usage class 8d98410f). The
// open handler's line is the shell's own "cannot create", already naming the
// path, so it carries the member and the brief leftover sentence like the
// program hint does.
func TestRedirectLeftoverIsBrief(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "alpha", "old"), 0o750); err != nil {
		t.Fatal(err)
	}
	orig := leftoverAt
	leftoverAt = func(name string, unreachable bool) string { return leftoverAs(root, name, os.Geteuid(), unreachable) }
	defer func() { leftoverAt = orig }()
	var errOut bytes.Buffer
	s := &session{offline: map[string]bool{"alpha": true}, net: &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha", Host: "192.0.2.1", Kind: netfile.SSH}}}, opts: Options{
		In: strings.NewReader(""), Command: "echo hi > /alpha/old/x; echo st=$?",
		Out: io.Discard, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("Run = %v, want the echo's success", err)
	}
	want := "bssh: 1: cannot create /alpha/old/x: alpha is offline; /alpha is a leftover directory, not alpha's mount: look at it from a plain shell on the driver, outside bssh\n"
	if errOut.String() != want {
		t.Fatalf("stderr = %q, want %q", errOut.String(), want)
	}
}
