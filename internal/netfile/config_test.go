package netfile

import (
	"errors"
	"io/fs"
	"os"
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
	for _, tc := range []struct{ name, host string }{
		{"alpha", "other@192.0.2.2"}, // already listed
		{"delta", ""},                // no destination
		{"delta", "a b"},             // would split into two fields
		{"bad/name", "local"},        // not a machine name
	} {
		if err := Append(path, tc.name, tc.host); err == nil {
			t.Errorf("Append(%q, %q) succeeded", tc.name, tc.host)
		}
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(data) {
		t.Errorf("a refused Append changed the file: %q, %v", after, err)
	}
}

func TestConfigDir(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", "/some/where")
	if dir, err := ConfigDir(); err != nil || dir != "/some/where" {
		t.Errorf("ConfigDir = %q, %v", dir, err)
	}
	t.Setenv("BSSH_CONFIG_DIR", "")
	t.Setenv("XDG_CONFIG_HOME", "/xdg")
	if dir, err := ConfigDir(); err != nil || dir != filepath.Join("/xdg", "bssh") {
		t.Errorf("ConfigDir = %q, %v", dir, err)
	}
}
