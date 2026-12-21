// Package usage records how bssh is used: one JSON line per run in a private
// file under the user's state directory, so a person (`bssh usage`) and the
// plant can see where it fails and what is slow (design.md, "Usage log").
//
// Logging never changes a run: every error here is swallowed, the file is
// appended with one write per line, and its directory and file are private.
package usage

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/genaforvena/bssh/internal/home"
)

// record is one line of the log, with the plant's field names.
type record struct {
	Time    string   `json:"ts"`
	Who     string   `json:"who"`
	Net     string   `json:"net"`
	Cmd     string   `json:"cmd"`
	RC      int      `json:"rc"`
	Millis  int64    `json:"ms"`
	Err     string   `json:"err"`
	Members []string `json:"members"`
}

// cmdLimit is how much of the command line a record keeps.
const cmdLimit = 200

// Limits on one log line: the design promises a single append below 4 KB, and
// an sshfs or mount storm can print megabytes of error text, a huge network
// name and thousands of member names in one run. The rest of a line (time,
// who, cmd, rc, ms) is at most a few hundred bytes. memberCount also keeps a
// 300-member network from writing a line of its own.
const (
	netLimit    = 128
	errLimit    = 512
	memberLimit = 64
	memberCount = 32
)

// Entry is one run of bssh, as the log line holds it.
type Entry struct {
	When    time.Time
	Who     string // tty, unit or other
	Net     string
	Cmd     string
	RC      int
	Elapsed time.Duration
	Err     string
	Members []string
}

// Who says what ran bssh: a terminal, a systemd service or unit, or another
// program.
func Who(stdinIsTTY, stdoutIsTTY bool, invocationID string) string {
	switch {
	case stdinIsTTY && stdoutIsTTY:
		return "tty"
	case invocationID != "":
		return "unit"
	}
	return "other"
}

// Dir is where the log lives: BSSH_STATE_DIR when set, else bssh under the
// user's state directory ($XDG_STATE_HOME, else ~/.local/state, as systemd
// and the XDG spec read it; ~ is the account database's when HOME is unset).
func Dir() (string, error) {
	if dir := os.Getenv("BSSH_STATE_DIR"); dir != "" {
		return dir, nil
	}
	if base := os.Getenv("XDG_STATE_HOME"); base != "" {
		return filepath.Join(base, "bssh"), nil
	}
	dir, err := home.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ".local", "state", "bssh"), nil
}

// Path is the log file.
func Path(dir string) string { return filepath.Join(dir, "usage.jsonl") }

// FirstError is the first line bssh printed that starts with "bssh:", else the
// first ssh or mount error line, else the first other line: the shell's own
// errors ("cat: /x: No such file", `"name": no command`) are unprefixed, and
// they are the reason a run failed. Empty when there is none. A prompt or a
// progress line is not an error, so only the first line is kept as that last
// resort.
//
// "bssh: <member> is offline" and "bssh: <cmd>: running on <member>" are
// warnings, not the reason a run failed: a successful command may print one
// and touch no member of a sleeping network, and a failed one may have its
// real error after the warning. So a later bssh line wins over them; one is
// kept only when nothing else was printed. "bssh: BSSH_SKIP names
// <name>, which is not a machine of <network>" is the same kind of notice --
// the skip list was set by whoever started the run, not by the command -- so
// it is dropped too.
func FirstError(lines ...string) string {
	first, warning, fallback, other := "", "", "", ""
	for _, text := range lines {
		for _, line := range strings.Split(text, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if strings.HasPrefix(line, "bssh:") {
				if isWarning(line) {
					if warning == "" {
						warning = line
					}
					continue
				}
				if isSkipNotice(line) {
					continue
				}
				if first == "" {
					first = line
				}
				continue
			}
			if fallback == "" && isToolError(line) {
				fallback = line
				continue
			}
			if other == "" && !isNoise(line) {
				other = line
			}
		}
	}
	if first != "" {
		return first
	}
	if warning != "" {
		return warning
	}
	if fallback != "" {
		return fallback
	}
	return other
}

// isOfflineWarning reports whether line is bssh's notice that a member did not
// answer ("bssh: beta is offline"), as offline.go prints it, with the mount's
// own reason in parentheses when it has one ("bssh: beta is offline
// (fusermount3: mount failed: Operation not permitted)").
func isOfflineWarning(line string) bool {
	if !strings.HasPrefix(line, "bssh: ") {
		return false
	}
	if strings.HasSuffix(line, " is offline") {
		return true
	}
	// The reason in parentheses is the mount's own last words, so anything
	// may be inside it: only the " is offline (" before the closing ")" is
	// the notice.
	rest, ok := strings.CutSuffix(line, ")")
	if !ok {
		return false
	}
	_, _, found := strings.Cut(rest, " is offline (")
	return found
}

// isRunningNotice reports whether line is bssh's notice that a command ran on
// another machine ("bssh: uptime: running on beta"), as exec.go prints it
// (design rule 4): it says where, not that anything failed.
func isRunningNotice(line string) bool {
	return strings.HasPrefix(line, "bssh: ") && strings.Contains(line, ": running on ")
}

// isWarning reports whether line is bssh's notice of what it did -- a member
// that did not answer, a command it ran elsewhere -- rather than why a run
// failed. A successful run may print one, and a failed one may have its real
// error after it, so FirstError keeps it only when nothing else was printed.
func isWarning(line string) bool {
	return isOfflineWarning(line) || isRunningNotice(line) || isAmbiguityNotice(line)
}

// isAmbiguityNotice reports whether line is bssh's notice that a network name
// is also a member's, so a bare command ran in the driver's shell (cmd/bssh
// main.go, #817/#820/#827): it says where the command ran, not that it failed,
// and the owner's successful `router hostname` runs were logged as errors. The
// closing line after the output ("the output above is from this machine's
// shell ...") is the same notice, repeated where a person reads it (#1234).
func isAmbiguityNotice(line string) bool {
	if !strings.HasPrefix(line, "bssh: ") {
		return false
	}
	return strings.Contains(line, " is both a network and a member of it; ") ||
		strings.HasPrefix(line, "bssh: the output above is from this machine's shell, here, not from ")
}

// isSkipNotice reports whether line is bssh's notice that BSSH_SKIP named a
// member the network does not have ("bssh: BSSH_SKIP names note3, ..."), as
// offline.go and join.go print it.
func isSkipNotice(line string) bool {
	return strings.HasPrefix(line, "bssh: BSSH_SKIP")
}

// isNoise reports whether line is bssh's own progress notice (a mount
// starting), the prompt, or a shell trace ("+ echo hi", from `set -x`), rather
// than an error: none says why a run failed. The prompt is the machine and
// directory then " $ " (or "> " for a continuation), as the shell draws it.
func isNoise(line string) bool {
	if strings.HasPrefix(line, "mounting ") {
		return true
	}
	return strings.HasSuffix(line, "$") || line == ">" || strings.HasPrefix(line, "+ ")
}

// isToolError reports whether line is an error printed by ssh or a mount
// command, rather than bssh's own output.
func isToolError(line string) bool {
	for _, prefix := range []string{"ssh:", "fuse:", "fusermount", "mount:", "adb:", "sudo:"} {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

// Cut shortens the command words to cmdLimit bytes without splitting a
// character, and makes them one line: a newline or tab in a word is written as
// a space, as `bssh usage` shows them on one line.
func Cut(words []string) string {
	line := strings.Join(words, " ")
	line = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, line)
	return cutUTF8(line, cmdLimit)
}

// cutUTF8 shortens s to at most n bytes without splitting a character.
func cutUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	cut := n
	for cut > 0 && !utf8Start(s[cut]) {
		cut--
	}
	return s[:cut]
}

// utf8Start reports whether b starts a rune (is not a continuation byte).
func utf8Start(b byte) bool { return b&0xC0 != 0x80 }

// Record appends e as one line to the log in dir, creating dir (0700) and the
// file (0600) as needed. It reports nothing: a run must not fail or slow down
// because its line could not be written.
func Record(dir string, e Entry) {
	if dir == "" {
		return
	}
	// MkdirAll leaves an existing directory's mode alone, and umask trims
	// the mode of a new one: a new directory is made private, an existing one
	// (a read-only one too) is left as it is.
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return
		}
		if err := os.Chmod(dir, 0o700); err != nil { //nolint:gosec // the log is private: 0700 is the point
			return
		}
	} else if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	// A struct, not a map: the field order is fixed in the line. Net, Err and
	// the member names are cut, and the member list is capped, so the line
	// stays below 4 KB (see the limits above).
	if e.Members == nil {
		e.Members = []string{}
	}
	e.Net = cutUTF8(e.Net, netLimit)
	e.Err = cutUTF8(e.Err, errLimit)
	if len(e.Members) > memberCount {
		e.Members = e.Members[:memberCount]
	}
	for i, m := range e.Members {
		e.Members[i] = cutUTF8(m, memberLimit)
	}
	line, err := json.Marshal(record{
		Time:    e.When.UTC().Format(time.RFC3339),
		Who:     e.Who,
		Net:     e.Net,
		Cmd:     e.Cmd,
		RC:      e.RC,
		Millis:  e.Elapsed.Milliseconds(),
		Err:     e.Err,
		Members: e.Members,
	})
	if err != nil {
		return
	}
	line = append(line, '\n')
	f, err := os.OpenFile(Path(dir), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	var start int64
	if fi, err := f.Stat(); err == nil {
		start = fi.Size()
	}
	if n, err := f.Write(line); err != nil || n < len(line) { // one write per line, below 4 KB
		cutBack(f, start, int64(n))
	}
}

// cutBack removes a short write from the log: the kernel stored n of the line's
// bytes (a file-size limit, a quota, a full disk) and sent the rest back with an
// error. Under an exclusive lock, when the file still ends exactly there, it is
// cut back to start, so no half line stays to poison the readers. If another run
// appended after the cut, the cut line is left: readers skip a line that is not
// a whole record, and rewriting a tail under O_APPEND (whose writes ignore an
// offset) would risk the other run's line.
func cutBack(f *os.File, start, n int64) {
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return
	}
	defer func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }()
	fi, err := f.Stat()
	if err != nil || fi.Size() != start+n {
		return
	}
	_ = f.Truncate(start)
}
