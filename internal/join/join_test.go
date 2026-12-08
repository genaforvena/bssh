package join

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestStateScript(t *testing.T) {
	root := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Symlink("/", filepath.Join(root, "alpha")))
	must(os.Mkdir(filepath.Join(root, "beta"), 0o700))
	must(os.Mkdir(filepath.Join(root, "gamma"), 0o700))
	must(os.WriteFile(filepath.Join(root, "gamma", "x"), nil, 0o600))
	must(os.Symlink("/nowhere", filepath.Join(root, "delta")))
	cmd := exec.Command("sh")
	cmd.Stdin = strings.NewReader(stateScript(root, "alpha", []string{"alpha", "beta", "gamma", "delta", "epsilon"}))
	out, err := cmd.Output()
	must(err)
	if got, want := strings.Join(strings.Fields(string(out)), " "), "done done taken taken free"; got != want {
		t.Fatalf("states = %q; want %q", got, want)
	}
}
