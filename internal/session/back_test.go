package session

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

// TestBackMountIsSharedPerMember checks that the reverse mount (this machine
// at /<driver> on a member) goes through the mount holder like the forward
// ones (row 9.2): two sessions on one network share one sshfs on a member, and
// two members get one each. Before, every session ran its own sshfs on the
// same remote point and the losers' starts failed with "failed to access
// mountpoint /alpha: Permission denied" (row 9.6 in CI).
//
// A stub ssh stands in for the member: it says the point is mounted (the
// mountpoint wait and the holder's mounts read), and otherwise stays running
// like sshfs -o passive.
func TestBackMountIsSharedPerMember(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	script := "#!/bin/sh\n" +
		"echo \"$*\" >> " + log + "\n" +
		"case \"$*\" in\n" +
		"*mountpoint*|*mounts*) exit 0;;\n" +
		"*\" uname -s\") echo Linux; exit 0;;\n" +
		"esac\n" +
		"exec sleep 300\n"
	stub := filepath.Join(dir, "ssh")
	if err := os.WriteFile(stub, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stub, 0o755); err != nil { //nolint:gosec // a test stub must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"},
		{Name: "beta", Host: "beta", Kind: netfile.SSH},
		{Name: "gamma", Host: "gamma", Kind: netfile.SSH},
	}}
	var errb bytes.Buffer
	sessions := make([]*session, 3)
	for i := range sessions {
		sessions[i] = &session{net: n, opts: Options{Err: &errb, Log: &errb}}
		if err := sessions[i].mountBack(); err != nil {
			t.Fatalf("session %d: mountBack = %v\n%s", i, err, errb.String())
		}
	}
	t.Cleanup(func() {
		for _, s := range sessions {
			s.unmountAll()
		}
	})

	if n := countLines(t, log, "sshfs -o passive"); n != 2 {
		t.Fatalf("%d sshfs started for three sessions on two members, want 2 (one per member)\n%s",
			n, lines(t, log))
	}
	// Two references on beta: dropping one keeps its mount, the last ends it.
	point := "/alpha"
	if err := sessions[0].shared[0].close(); err != nil {
		t.Fatal(err)
	}
	sessions[0].shared = sessions[0].shared[1:]
	if _, err := os.Stat(pathsFor(point + "@beta").state); err != nil {
		t.Fatalf("beta's mount ended while a session still used it: %v", err)
	}
}

// countLines is how many lines of path contain want.
func countLines(t *testing.T, path, want string) int {
	t.Helper()
	n := 0
	for _, line := range strings.Split(lines(t, path), "\n") {
		if strings.Contains(line, want) {
			n++
		}
	}
	return n
}

// lines is path's text, or "" when it does not exist yet.
func lines(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}
