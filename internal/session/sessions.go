package session

// Session registry: every running session records itself under the per-user
// temporary directory so `bssh show` can list the sessions open on a network
// (design: One command shows the state; acceptance row 9.6). A SIGKILL leaves
// an entry behind, so readers drop entries whose process is gone.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Info is one open session, as `bssh show` reports it.
type Info struct {
	PID   int
	Since time.Time
	TTY   string
}

func sessionStateDir() string {
	return filepath.Join(os.TempDir(), "bssh-sessions-"+strconv.Itoa(os.Getuid()))
}

// RegisterSession records this process as an open session of the network name
// and returns the function that removes the record. An unstructurable
// registry (no temporary directory) is not fatal: the session runs, unlisted.
func RegisterSession(name string) func() {
	dir := sessionStateDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return func() {}
	}
	path := filepath.Join(dir, strconv.Itoa(os.Getpid()))
	tty := "no terminal"
	if link, err := os.Readlink("/proc/self/fd/0"); err == nil && strings.HasPrefix(link, "/dev/") {
		tty = link
	}
	line := fmt.Sprintf("%s\t%d\t%s\n", name, time.Now().Unix(), tty)
	if err := os.WriteFile(path, []byte(line), 0o600); err != nil {
		return func() {}
	}
	return func() { _ = os.Remove(path) }
}

// Sessions lists the sessions open on the network name now, oldest first. An
// entry whose process is gone is removed, not listed.
func Sessions(name string) []Info {
	dir := sessionStateDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Info
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		path := filepath.Join(dir, e.Name())
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		f := strings.Split(strings.TrimRight(string(b), "\n"), "\t")
		if len(f) != 3 {
			continue
		}
		if !processAlive(pid) {
			_ = os.Remove(path)
			continue
		}
		if f[0] != name {
			continue
		}
		since, err := strconv.ParseInt(f[1], 10, 64)
		if err != nil {
			continue
		}
		out = append(out, Info{PID: pid, Since: time.Unix(since, 0), TTY: f[2]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since.Before(out[j].Since) })
	return out
}
