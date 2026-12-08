package netfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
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
