package session

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestForwardMountedStopsWhenTheHolderSaysTheMountEnded: a holder whose sshfs
// died at once (no FUSE, the member dropped after the probe) keeps serving,
// and the mount will never appear. The wait must end on the holder's log line,
// not spend mountWait (10 s) on a certain failure.
func TestForwardMountedStopsWhenTheHolderSaysTheMountEnded(t *testing.T) {
	log := filepath.Join(t.TempDir(), "m.log")
	if err := os.WriteFile(log, []byte("fusermount3: mount failed: Operation not permitted\nbssh: "+mountEnded+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	m := &sharedMount{point: filepath.Join(t.TempDir(), "never"), log: log}
	start := time.Now()
	if forwardMounted(m) {
		t.Fatal("a mount that never appeared was reported as mounted")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("the wait took %s: the holder's ended line did not end it", d)
	}
}

// TestMountFailedReadsTheHolderLog: only the holder's own ended line counts,
// and a missing log is not a failure.
func TestMountFailedReadsTheHolderLog(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain.log")
	if err := os.WriteFile(plain, []byte("mounting beta:/ at /beta\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if mountFailed(&sharedMount{log: plain}) {
		t.Fatal("a log without the ended line reads as a failed mount")
	}
	if mountFailed(&sharedMount{log: filepath.Join(dir, "missing.log")}) {
		t.Fatal("a missing log reads as a failed mount")
	}
	if mountFailed(&sharedMount{}) {
		t.Fatal("a mount without a log reads as a failed mount")
	}
	ended := filepath.Join(dir, "ended.log")
	if err := os.WriteFile(ended, []byte("bssh: "+mountEnded+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !mountFailed(&sharedMount{log: ended}) {
		t.Fatal("the ended line is not read as a failed mount")
	}
}
