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
