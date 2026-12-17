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

// sessionStateDirs are the per-user session registries. A session's directory
// is os.TempDir() of the process that started it, so two sessions of one
// machine can sit in different directories: /tmp by default, $TMPDIR
// (/var/tmp) when the shell or unit sets it (#920: two sessions were open and
// `bssh show` said none, because it read only its own process's directory).
// /tmp is always read, since it is the default and the one every process
// shares; $TMPDIR is added when it names another.
func sessionStateDirs() []string {
	name := "bssh-sessions-" + strconv.Itoa(os.Getuid())
	dirs := []string{filepath.Join("/tmp", name)}
	if tmp := os.TempDir(); tmp != "/tmp" {
		dirs = append(dirs, filepath.Join(tmp, name))
	}
	return dirs
}

// RegisterSession records this process as an open session of the network name
// and returns the function that removes the record. It writes in every state
// directory so a `bssh show` run under any TMPDIR lists it. An unstructurable
// registry (no temporary directory to write in) is not fatal: the session
// runs, unlisted.
func RegisterSession(name string) func() {
	path := strconv.Itoa(os.Getpid())
	tty := "no terminal"
	if link, err := os.Readlink("/proc/self/fd/0"); err == nil && strings.HasPrefix(link, "/dev/") {
		tty = link
	}
	line := fmt.Sprintf("%s\t%d\t%s\n", name, time.Now().Unix(), tty)
	var written []string
	for _, dir := range sessionStateDirs() {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			continue
		}
		p := filepath.Join(dir, path)
		if err := os.WriteFile(p, []byte(line), 0o600); err != nil {
			continue
		}
		written = append(written, p)
	}
	return func() {
		for _, p := range written {
			_ = os.Remove(p)
		}
	}
}

// Sessions lists the sessions open on the network name now, oldest first. An
// entry whose process is gone is removed, not listed. One session written in
// several state directories is listed once.
func Sessions(name string) []Info {
	return sessionsIn(sessionStateDirs(), name)
}

// sessionsIn is Sessions over the given state directories.
func sessionsIn(dirs []string, name string) []Info {
	var out []Info
	seen := map[int]bool{}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			pid, err := strconv.Atoi(e.Name())
			if err != nil || seen[pid] {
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
			seen[pid] = true
			if f[0] != name {
				continue
			}
			since, err := strconv.ParseInt(f[1], 10, 64)
			if err != nil {
				continue
			}
			out = append(out, Info{PID: pid, Since: time.Unix(since, 0), TTY: f[2]})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Since.Before(out[j].Since) })
	return out
}
