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
	dir := sessionStateDir()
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
	write := func(pid int, name string, since int64, tty string) string {
		path := filepath.Join(dir, strconv.Itoa(pid))
		if err := os.WriteFile(path, []byte(fmt.Sprintf("%s\t%d\t%s\n", name, since, tty)), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	older := write(live, "net-test", now-60, "/dev/pts/1")
	newer := write(otherLive, "net-test", now, "/dev/pts/2")
	deadPath := write(deadPID, "net-test", now, "/dev/pts/4")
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
