package session

import (
	"errors"
	"os"
	"testing"
)

// TestHolderRemoveFilesKeepsNewHolder checks the last drop's cleanup: the
// unmount is slow, and a new session may have started a new holder for the
// same point meanwhile. The old holder must remove only files that still
// name it, or it deletes the new holder's socket and state (row 10.2: the
// second command in a session then cannot dial the mount).
func TestHolderRemoveFilesKeepsNewHolder(t *testing.T) {
	point := t.TempDir() + "/beta"
	p := pathsFor(point)
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer refs.close()
	h := &holder{point: point, paths: p, refs: refs}
	touch := func() {
		t.Helper()
		for _, f := range []string{p.sock, p.log} {
			if err := os.WriteFile(f, nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	exists := func(f string) bool {
		t.Helper()
		_, err := os.Stat(f)
		return err == nil
	}

	// A newer holder owns the point: nothing is removed.
	touch()
	if _, err := refs.add(1, os.Getpid()+1); err != nil {
		t.Fatal(err)
	}
	h.removeFiles(nil)
	for _, f := range []string{p.sock, p.state, p.log} {
		if !exists(f) {
			t.Fatalf("%s was removed while a newer holder owned it", f)
		}
	}

	// This holder still owns the point: its files go.
	if _, err := refs.add(-1, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := refs.add(1, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	h.removeFiles(errors.New("zeroState failed"))
	for _, f := range []string{p.sock, p.state, p.log} {
		if exists(f) {
			t.Fatalf("%s survives its own holder's cleanup", f)
		}
	}
}
