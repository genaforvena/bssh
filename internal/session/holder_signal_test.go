package session

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestHolderEndsOnSignal: a terminating signal on the holder (a service stop,
// a kill) must end its mount as the last drop does: unmount, wait for the
// mount's process, remove the socket and state. Before, the signal ended the
// process at once (rc 143): the mount stayed until the kernel's lazy cleanup
// and the state file was left behind. SIGHUP is a service hangup and takes the
// same path.
//
// The holder is the test binary re-executed as the hidden subcommand
// (main_test.go). A back mount is used because its "is it mounted" check is the
// ssh stub's exit status, and the unmount is the fusermount stub's call.
func TestHolderEndsOnSignal(t *testing.T) {
	// Short subtest names: the holder's socket path is length-limited.
	for name, sig := range map[string]syscall.Signal{"TERM": syscall.SIGTERM, "HUP": syscall.SIGHUP} {
		t.Run(name, func(t *testing.T) { holderEndsOnSignal(t, sig) })
	}
}

func holderEndsOnSignal(t *testing.T, sig syscall.Signal) {
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	for name, script := range map[string]string{
		"ssh":         "#!/bin/sh\necho ssh \"$@\" >> " + calls + "\nexit 0\n",
		"fusermount3": "#!/bin/sh\necho fusermount \"$@\" >> " + calls + "\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil { //nolint:gosec // a test stub
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	// A short TMPDIR: the holder's unix socket path must stay under the
	// kernel's ~108 byte limit, and t.TempDir() names include the test name.
	short, err := os.MkdirTemp("", "hs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(short) })
	t.Setenv("TMPDIR", short)
	point := filepath.Join(t.TempDir(), "beta")
	if err := os.Mkdir(point, 0o750); err != nil {
		t.Fatal(err)
	}
	m, err := acquireMount(point, []string{"back", "alpha"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = syscall.Kill(m.holder, syscall.SIGKILL) })
	// The holder's signal handler is set at the start of serve, after the
	// socket the dial above connected to exists: give it a moment, so the
	// SIGTERM is not the default end.
	time.Sleep(200 * time.Millisecond)
	if err := syscall.Kill(m.holder, sig); err != nil {
		t.Fatal(err)
	}
	p := pathsFor(point + "@alpha")
	deadline := time.Now().Add(5 * time.Second)
	for {
		b, _ := os.ReadFile(calls)
		_, sockErr := os.Stat(p.sock)
		_, stateErr := os.Stat(p.state)
		if strings.Contains(string(b), "-uz "+point) &&
			errors.Is(sockErr, fs.ErrNotExist) && errors.Is(stateErr, fs.ErrNotExist) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("after %s: calls %q, socket %v, state %v; want the mount unmounted and the files removed", sig,
				string(b), sockErr, stateErr)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
