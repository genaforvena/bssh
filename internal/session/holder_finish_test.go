package session

import (
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

// TestHolderRemoveFilesLocked checks the last drop's cleanup: it runs under
// the state lock drop took, so no new holder can have started meanwhile and
// the files removed are this holder's own (row 10.2).
func TestHolderRemoveFilesLocked(t *testing.T) {
	point := t.TempDir() + "/beta"
	p := pathsFor(point)
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer refs.close()
	h := &holder{point: point, paths: p, refs: refs}
	for _, f := range []string{p.sock, p.log, p.state} {
		if err := os.WriteFile(f, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := refs.lockFile(); err != nil {
		t.Fatal(err)
	}
	h.removeFilesLocked(nil)
	if err := refs.unlockFile(); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{p.sock, p.log, p.lock} {
		if _, err := os.Stat(f); err == nil {
			t.Fatalf("%s survives its own holder's cleanup", f)
		}
	}
	// A failed state clear leaves the state file to be removed too.
	if err := os.WriteFile(p.state, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := refs.lockFile(); err != nil {
		t.Fatal(err)
	}
	h.removeFilesLocked(errors.New("zeroState failed"))
	if err := refs.unlockFile(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p.state); err == nil {
		t.Fatal("the state file survives a failed clear")
	}
}

// TestHolderDropHoldsStateLock checks the window between the last drop and the
// unmount: drop keeps the state lock until finish has unmounted and removed
// the files, so a session starting a new holder cannot mount the point and
// have its mount torn down by the old holder's late unmount (row 10.2).
func TestHolderDropHoldsStateLock(t *testing.T) {
	point := t.TempDir() + "/beta"
	refs, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", t.TempDir()+"/sock")
	if err != nil {
		t.Fatal(err)
	}
	h := &holder{point: point, paths: pathsFor(point), refs: refs, stop: func() {}, ln: ln}
	if _, err := refs.add(1, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	last, finish := h.drop()
	if !last {
		t.Fatal("the only reference was not the last")
	}
	// A session starting a new holder now blocks on the lock.
	other, err := openMountRefs(point)
	if err != nil {
		t.Fatal(err)
	}
	defer other.close()
	locked := make(chan error, 1)
	go func() { locked <- other.lockFile() }()
	select {
	case err := <-locked:
		_ = err
		t.Fatal("a new holder could take the state lock before the unmount")
	case <-time.After(200 * time.Millisecond):
	}
	finish()
	select {
	case err := <-locked:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("the state lock was not released after finish")
	}
	_ = other.unlockFile()
}
