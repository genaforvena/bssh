package join

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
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

// TestJoinLoginHint: a member that refuses the key is told what to type (row
// 9.3: a member needing a password for join says to run bssh join NAME), not
// just the raw ssh error.
func TestJoinLoginHint(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\necho 'Permission denied (publickey,password).' >&2\nexit 255\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "beta", Host: "user@host"}}}
	err := Join(context.Background(), n, Options{})
	if err == nil || !strings.Contains(err.Error(), "run bssh join home from a terminal") {
		t.Fatalf("Join with a refused key = %v", err)
	}
}

// TestJoinTimeoutNoHint: an unreachable member (ssh timed out, no refusal of
// the key) must not be told to join: the join cannot help a dead connection.
func TestJoinTimeoutNoHint(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\necho 'Connection timed out during banner exchange' >&2\nexit 255\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "beta", Host: "user@host"}}}
	err := Join(context.Background(), n, Options{})
	if err == nil || strings.Contains(err.Error(), "bssh join home") {
		t.Fatalf("Join with an unreachable member = %v", err)
	}
}

// TestSSHRunnerBounded checks what row 4.5 needs of the preflight's ssh: a
// connect timeout and BatchMode, so an offline member fails in bounded time
// instead of hanging on the 75 s TCP default or asking for a password with no
// terminal. A stub ssh on PATH records its arguments.
func TestSSHRunnerBounded(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$*\" > " + log + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, _ = SSHRunner(netfile.Machine{Name: "beta", Host: "user@host"})(context.Background(), "in", "sh", "-c", "true")
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ConnectTimeout=10", "BatchMode=yes", "user@host", "sh -c true"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("ssh args %q do not contain %q", got, want)
		}
	}
}
