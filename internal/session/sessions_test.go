package session

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// The registry lists live sessions of the network asked for, oldest first,
// and drops an entry whose process is gone instead of listing it.
func TestSessionsListsLiveEntries(t *testing.T) {
	dirs := sessionStateDirs()
	dir := dirs[0]
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	sleeper := exec.Command("sleep", "5")
	if err := sleeper.Start(); err != nil {
		t.Skipf("cannot start a second live process: %v", err)
	}
	defer func() { _ = sleeper.Process.Kill(); _ = sleeper.Wait() }()
	live, otherLive := os.Getpid(), sleeper.Process.Pid
	// A pid that is certainly gone: one just exited.
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatalf("true: %v", err)
	}
	deadPID := dead.Process.Pid

	now := time.Now().Unix()
	write := func(dir string, pid int, name string, since int64, tty string) string {
		path := filepath.Join(dir, strconv.Itoa(pid))
		if err := os.WriteFile(path, []byte(fmt.Sprintf("%s\t%d\t%s\n", name, since, tty)), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	older := write(dir, live, "net-test", now-60, "/dev/pts/1")
	newer := write(dir, otherLive, "net-test", now, "/dev/pts/2")
	deadPath := write(dir, deadPID, "net-test", now, "/dev/pts/4")
	defer func() { _ = os.Remove(older); _ = os.Remove(newer) }()

	got := Sessions("net-test")
	if len(got) != 2 || got[0].PID != live || got[0].TTY != "/dev/pts/1" || got[1].PID != otherLive {
		t.Fatalf("Sessions = %+v, want pid %d then %d, oldest first", got, live, otherLive)
	}
	if other := Sessions("other-net"); len(other) != 0 {
		t.Fatalf("Sessions(other-net) = %+v, want none", other)
	}
	if _, err := os.Stat(deadPath); !os.IsNotExist(err) {
		t.Fatalf("dead entry %s was not removed: %v", deadPath, err)
	}
}

// A session started under another TMPDIR writes its entry in that directory
// only, and is still listed (#920: two open sessions, show said none); one
// entry found in two directories is listed once.
func TestSessionsReadsEveryRegistry(t *testing.T) {
	a, b := t.TempDir(), t.TempDir()
	now := time.Now().Unix()
	line := fmt.Sprintf("net-test\t%d\t/dev/pts/9\n", now)
	for _, p := range []string{
		filepath.Join(a, strconv.Itoa(os.Getpid())),
		filepath.Join(b, strconv.Itoa(os.Getppid())),
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(line), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := sessionsIn([]string{a, b}, "net-test")
	if len(got) != 2 {
		t.Fatalf("sessionsIn over two registries = %+v, want 2", got)
	}
	if got := sessionsIn([]string{a, a}, "net-test"); len(got) != 1 {
		t.Fatalf("the same entry in one registry twice = %+v, want 1", got)
	}
}

// RegisterSession writes in every state directory and its unregister removes
// all of them, so a show under any TMPDIR lists the session and none keeps a
// stale entry.
func TestRegisterSessionInEveryDir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	unregister := RegisterSession("net-test")
	defer unregister()
	dirs := sessionStateDirs()
	if len(dirs) != 2 || dirs[0] != filepath.Join("/tmp", "bssh-sessions-"+strconv.Itoa(os.Getuid())) ||
		dirs[1] != filepath.Join(tmp, "bssh-sessions-"+strconv.Itoa(os.Getuid())) {
		t.Fatalf("sessionStateDirs() = %v, want /tmp then $TMPDIR", dirs)
	}
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, strconv.Itoa(os.Getpid()))); err != nil {
			t.Fatalf("no session entry in %s: %v", dir, err)
		}
	}
	unregister()
	for _, dir := range dirs {
		if _, err := os.Stat(filepath.Join(dir, strconv.Itoa(os.Getpid()))); !os.IsNotExist(err) {
			t.Fatalf("entry in %s survived unregister: %v", dir, err)
		}
	}
}
