package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMakeMountPoint: a point that is already a directory passes (it is every
// later session's case), a missing one is made, and one whose stat fails like a
// dead mount's (the kernel answers EIO) is named as the mount it is, not as
// MkdirAll's `mkdir /x: file exists` -- the owner saw that line for
// `cat /router/etc/hostname` when /router was a mount that stopped answering.
func TestMakeMountPoint(t *testing.T) {
	dir := t.TempDir()
	if err := makeMountPoint(dir); err != nil {
		t.Fatalf("an existing directory: %v", err)
	}
	missing := filepath.Join(dir, "made")
	if err := makeMountPoint(missing); err != nil {
		t.Fatalf("a missing point: %v", err)
	}
	if info, err := os.Stat(missing); err != nil || !info.IsDir() {
		t.Fatalf("the point was not made: %v", err)
	}
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := makeMountPoint(file); err == nil {
		t.Fatal("a plain file was accepted as a mount point")
	}
	// A point that is there but cannot be read: a symlink loop makes MkdirAll
	// fail with "file exists" (mkdir sees EEXIST) while stat fails with ELOOP,
	// the same shape as a mount that stopped answering (stat fails with EIO).
	loop := filepath.Join(dir, "loop")
	if err := os.Symlink("loop", loop); err != nil {
		t.Fatal(err)
	}
	err := makeMountPoint(loop)
	if err == nil {
		t.Fatal("a point whose stat fails was accepted")
	}
	if !strings.Contains(err.Error(), "mounted but not answering") || !strings.Contains(err.Error(), "unmount") {
		t.Fatalf("the error does not name the mount and the fix: %v", err)
	}
}

// TestDeadMountErrorInWakeAsksOwner: in a mind's wake the unmount the
// dead-mount line names is not something the wake may run (mount is the
// owner's act, as join is), so the line says whom to ask instead (DM #1165).
// Outside a wake it is unchanged.
func TestDeadMountErrorInWakeAsksOwner(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "")
	plain := deadMountError{name: "router"}.Error()
	if strings.Contains(plain, "ask the owner") {
		t.Errorf("outside a wake the line names the owner: %q", plain)
	}
	t.Setenv("BSSH_NO_JOIN", "1")
	inWake := deadMountError{name: "router"}.Error()
	if !strings.HasPrefix(inWake, plain) || !strings.Contains(inWake, "ask the owner") {
		t.Errorf("in a wake the line does not say whom to ask: %q", inWake)
	}
}

// TestDeadMountLine: the exported form says nothing for a usable path and the
// dead-mount line, naming the path's member, for one that cannot be read.
func TestDeadMountLine(t *testing.T) {
	if got := DeadMount(t.TempDir()); got != "" {
		t.Errorf("a readable directory = %q, want no line", got)
	}
	missing := filepath.Join(t.TempDir(), "nosuch")
	if got := DeadMount(missing); got != "" {
		t.Errorf("a missing path = %q, want no line", got)
	}
	file := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	point := filepath.Join(file, "router")
	got := DeadMount(point)
	want := strings.TrimPrefix(point, "/") + " is mounted but not answering (a dead mount); unmount it: fusermount3 -uz " + point
	if !strings.HasPrefix(got, want) {
		t.Errorf("a dead mount = %q, want it to start %q", got, want)
	}
}
