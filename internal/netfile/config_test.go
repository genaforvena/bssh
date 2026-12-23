package netfile

import (
	"errors"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

func writeNet(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	dir := t.TempDir()
	writeNet(t, filepath.Join(dir, "home.net"), "alpha local\n")
	writeNet(t, filepath.Join(dir, "lab"), "beta local\n")
	writeNet(t, filepath.Join(dir, "notes.txt"), "not a network\n")

	for _, arg := range []string{"home", "home.net"} {
		got, err := Find(dir, arg)
		if err != nil {
			t.Fatalf("Find(%q): %v", arg, err)
		}
		if want := filepath.Join(dir, "home.net"); got != want {
			t.Errorf("Find(%q) = %q, want %q", arg, got, want)
		}
	}
	// A file without the extension is still a network when named exactly.
	if got, err := Find(dir, "lab"); err != nil || got != filepath.Join(dir, "lab") {
		t.Errorf("Find(lab) = %q, %v", got, err)
	}
	// A path is used as given, with the extension added when it has none.
	if got, err := Find(dir, filepath.Join(dir, "home")); err != nil || got != filepath.Join(dir, "home.net") {
		t.Errorf("Find(path) = %q, %v", got, err)
	}
	// An exact file name wins even without the extension; the caller then
	// fails when it is not a network.
	if got, err := Find(dir, "notes.txt"); err != nil || got != filepath.Join(dir, "notes.txt") {
		t.Errorf("Find(notes.txt) = %q, %v", got, err)
	}
	if _, err := Find(dir, "missing"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Find(missing) error = %v, want not exist", err)
	}
	// A directory is not a network: ".", ".." and a subdirectory name matching
	// a candidate must read as absent so the caller can list the known ones.
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o750); err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{".", "..", "sub", filepath.Join(dir, "sub")} {
		if got, err := Find(dir, arg); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Find(%q) = %q, %v; want not exist for a directory", arg, got, err)
		}
	}
}

func TestList(t *testing.T) {
	dir := t.TempDir()
	writeNet(t, filepath.Join(dir, "b.net"), "beta local\n")
	writeNet(t, filepath.Join(dir, "a.net"), "alpha local\n")
	writeNet(t, filepath.Join(dir, "readme.md"), "ignored\n")

	got, err := List(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "a.net"), filepath.Join(dir, "b.net")}
	if len(got) != len(want) {
		t.Fatalf("List = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("List[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if got, err := List(filepath.Join(dir, "absent")); err != nil || got != nil {
		t.Errorf("List(absent) = %v, %v; want nil, nil", got, err)
	}
}

func TestNew(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "config")
	path, err := New(dir, "work")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "work.net"); path != want {
		t.Fatalf("New = %q, want %q", path, want)
	}
	if data, err := os.ReadFile(path); err != nil || len(data) != 0 {
		t.Fatalf("new network = %q, %v; want an empty file", data, err)
	}
	if _, err := New(dir, "work"); !errors.Is(err, fs.ErrExist) {
		t.Errorf("second New = %v, want exists", err)
	}
	if _, err := New(dir, "bad/name"); err == nil {
		t.Error("New accepted a name with a separator")
	}
}

// checkAppendRefusals: a destination Append cannot write is refused, and the
// file is left exactly as it was.
func checkAppendRefusals(t *testing.T, path, before string) {
	t.Helper()
	for _, tc := range []struct{ name, host string }{
		{"alpha", "other@192.0.2.2"},    // already listed
		{"delta", ""},                   // no destination
		{"delta", "a b"},                // would split into two fields
		{"bad/name", "local"},           // not a machine name
		{"epsilon", "host heavy"},       // the only word after a host is light
		{"epsilon", "-oProxyCommand=x"}, // read as an ssh option
		{"epsilon", "adb:"},             // adb with no serial
		{"epsilon", "local light"},      // this machine is not light
		{"epsilon", "alpha"},            // alpha is a member: a name, not a destination
	} {
		if err := Append(path, tc.name, tc.host); err == nil {
			t.Errorf("Append(%q, %q) succeeded", tc.name, tc.host)
		}
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != before {
		t.Errorf("a refused Append changed the file: %q, %v", after, err)
	}
}

func TestAppend(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "work.net")
	writeNet(t, path, "# comment\nalpha local")

	if err := Append(path, "beta", "nobody@192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	if err := Append(path, "gamma", "local"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# comment\nalpha local\nbeta nobody@192.0.2.1\ngamma local\n"; string(data) != want {
		t.Errorf("file = %q, want %q", data, want)
	}
	n, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, m := range n.Machines {
		order = append(order, m.Name)
	}
	if got := strings.Join(order, " "); got != "alpha beta gamma" {
		t.Errorf("order = %q", got)
	}
	if !n.Machines[2].Local() {
		t.Error("gamma local is not local")
	}

	// Nothing changes on refusal.
	checkAppendRefusals(t, path, string(data))

	// A light member and an adb device are written as the parser reads them.
	if err := Append(path, "router", "192.0.2.1 light"); err != nil {
		t.Fatal(err)
	}
	if err := Append(path, "phone", "adb:SERIAL"); err != nil {
		t.Fatal(err)
	}
	n, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if m := n.Machines[3]; m.Name != "router" || !m.Light() || m.ADB != "" {
		t.Errorf("router = %+v, want a light ssh member", m)
	}
	if m := n.Machines[4]; m.Name != "phone" || !m.Light() || m.ADB != "SERIAL" {
		t.Errorf("phone = %+v, want a light adb member", m)
	}
}

// TestAppendMemberNameNamesTheFix: a destination that is another member's name
// is refused with what to type instead, not written as a host (#1341: `bssh add
// demo other me` made `me` and `other` both mean this machine, and `show` then
// called `other` unreachable, so a person chased a network problem that did not
// exist).
func TestAppendMemberNameNamesTheFix(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.net")
	writeNet(t, path, "me local\n")
	err := Append(path, "other", "me")
	want := `"me" is a member of demo, not an SSH destination: to reach the machine me already names, use its destination (local), or write ` + "`other local`" + ` for this machine`
	if err == nil || err.Error() != want {
		t.Errorf("Append(other, me) = %v; want %q", err, want)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "me local\n" {
		t.Errorf("a refused Append changed the file: %q, %v", data, err)
	}
}

// TestAppendLocalDestinationBeatsMemberNamedLocal: "local" always means this
// machine, so a member literally named local must not make the advice refuse
// itself (#1350: `add x local` printed the identical refusal forever).
func TestAppendLocalDestinationBeatsMemberNamedLocal(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "demo.net")
	writeNet(t, path, "local alpha\n")
	if err := Append(path, "x", "local"); err != nil {
		t.Fatalf("Append(x, local) = %v", err)
	}
	n, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if m := n.Machines[1]; m.Name != "x" || !m.Local() {
		t.Errorf("x = %+v, want a local member", m)
	}
}

func TestRemove(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "work.net")
	writeNet(t, path, "# a comment about alpha\nalpha local\nbeta nobody@192.0.2.1\ngamma adb:SERIAL")
	if err := Remove(path, "beta"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Comments, order and a last line without a newline stay as they were.
	if want := "# a comment about alpha\nalpha local\ngamma adb:SERIAL"; string(data) != want {
		t.Errorf("file = %q, want %q", data, want)
	}
	n, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, m := range n.Machines {
		order = append(order, m.Name)
	}
	if got := strings.Join(order, " "); got != "alpha gamma" {
		t.Errorf("order = %q", got)
	}

	// A comment line starting with a machine's name is not that machine.
	writeNet(t, path, "alpha local\n# beta is on the desk\nbeta nobody@192.0.2.1\n")
	if err := Remove(path, "alpha"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "# beta is on the desk\nbeta nobody@192.0.2.1\n" {
		t.Errorf("file = %q, %v; want the comment and beta kept", data, err)
	}

	// An unknown name is refused, naming what the network has, and changes nothing.
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	err = Remove(path, "delta")
	if err == nil || !strings.Contains(err.Error(), "no machine delta") || !strings.Contains(err.Error(), "beta") {
		t.Errorf("Remove(delta) = %v; want an error naming beta", err)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
		t.Errorf("a refused Remove changed the file: %q, %v", after, err)
	}
	if err := Remove(path, "bad/name"); err == nil {
		t.Error("Remove accepted a name with a separator")
	}
	// Taking the last machine out leaves only the comments (an empty network,
	// which New also makes).
	if err := Remove(path, "beta"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "# beta is on the desk\n" {
		t.Errorf("file = %q, %v; want only the comment left", data, err)
	}
}

func TestConfigDir(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", "/some/where")
	if dir, err := ConfigDir(); err != nil || dir != "/some/where" {
		t.Errorf("ConfigDir = %q, %v", dir, err)
	}
	// A leading ~ or ~/ is the home directory, as a shell would expand it:
	// BSSH_CONFIG_DIR=~/bssh-test must not create a literal "~" directory.
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, tc := range []struct{ in, want string }{
		{"~/bssh-test", filepath.Join(home, "bssh-test")},
		{"~", home},
		{"~x", "~x"},         // a user name is not expanded
		{"/a/~/b", "/a/~/b"}, // only a leading ~ counts
	} {
		t.Setenv("BSSH_CONFIG_DIR", tc.in)
		got, err := ConfigDir()
		if err != nil || got != tc.want {
			t.Errorf("ConfigDir with BSSH_CONFIG_DIR=%q = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	t.Setenv("BSSH_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if dir, err := ConfigDir(); err != nil || dir != filepath.Join("/xdg", "bssh") {
		t.Errorf("ConfigDir = %q, %v", dir, err)
	}

	// An empty environment (a unit or cron job): ~ comes from the account
	// database, so the config is still found (row 9.3).
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("HOME", "")
	u, err := user.Current()
	if err != nil || u.HomeDir == "" {
		t.Skipf("no account home: %v", err)
	}
	if dir, err := ConfigDir(); err != nil || dir != filepath.Join(u.HomeDir, ".config", "bssh") {
		t.Errorf("ConfigDir without HOME = %q, %v; want under %q", dir, err, u.HomeDir)
	}
}

// TestNearName: a name one small edit from exactly one candidate is named as
// the typo; an exact name, a far name, or two equally near candidates are not.
func TestNearName(t *testing.T) {
	names := []string{"alpha", "beta", "router", "workstation"}
	for _, tc := range []struct {
		name  string
		names []string
		want  string
	}{
		{"alpa", names, "alpha"},
		{"routr", names, "router"},
		{"wrkstaton", names, "workstation"}, // two edits, a long name
		{"alhpa", names, "alpha"},           // a swap is one typo
		{"alpha", names, ""},                // exact: no typo
		{"delta", names, ""},                // two edits from the short beta
		{"nosuchprogram", names, ""},
		{"alpa", []string{"alpha", "alp"}, ""}, // a tie is no guess
		{"anything", nil, ""},
	} {
		if got := NearName(tc.name, tc.names); got != tc.want {
			t.Errorf("NearName(%q, %v) = %q, want %q", tc.name, tc.names, got, tc.want)
		}
	}
	if got := EditDistance("kitten", "sitting"); got != 3 {
		t.Errorf("EditDistance(kitten, sitting) = %d, want 3", got)
	}
	// A swap counts once (#1139: `shwo` for `show` is one typo, not two).
	if got := EditDistance("shwo", "show"); got != 1 {
		t.Errorf(`EditDistance(shwo, show) = %d, want 1`, got)
	}
}
