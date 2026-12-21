package usage

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestRecordLine reads back one line with the plant's field names.
func TestRecordLine(t *testing.T) {
	dir := t.TempDir()
	when := time.Date(2026, 12, 9, 19, 3, 4, 0, time.UTC)
	Record(dir, Entry{
		When: when, Who: "tty", Net: "home", Cmd: "home cat /etc/hostname",
		RC: 3, Elapsed: 1500 * time.Millisecond, Err: "bssh: beta is offline",
		Members: []string{"alpha", "beta"},
	})
	f, err := os.Open(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		t.Fatal("no line written")
	}
	var got map[string]any
	if err := json.Unmarshal(sc.Bytes(), &got); err != nil {
		t.Fatalf("%q: %v", sc.Text(), err)
	}
	want := map[string]any{
		"ts": "2026-12-09T19:03:04Z", "who": "tty", "net": "home",
		"cmd": "home cat /etc/hostname", "rc": float64(3), "ms": float64(1500),
		"err": "bssh: beta is offline", "members": []any{"alpha", "beta"},
	}
	for k, v := range want {
		if fmt.Sprint(got[k]) != fmt.Sprint(v) {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	if len(got) != len(want) {
		t.Errorf("line has %d fields, want %d: %v", len(got), len(want), got)
	}
	if sc.Scan() {
		t.Errorf("more than one line: %q", sc.Text())
	}
}

// TestPrivatePermissions: the directory is 0700 and the file 0600.
func TestPrivatePermissions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state", "bssh")
	Record(dir, Entry{When: time.Now()})
	di, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := di.Mode().Perm(); got != 0o700 {
		t.Errorf("dir mode = %o, want 700", got)
	}
	fi, err := os.Stat(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != 0o600 {
		t.Errorf("file mode = %o, want 600", got)
	}
}

// TestUnwritableLeavesNoTrace: a log that cannot be written is silently dropped,
// and Record returns normally, so the run it describes is unchanged.
func TestUnwritableLeavesNoTrace(t *testing.T) {
	dir := t.TempDir()
	// A directory where the log file goes: OpenFile fails, and nothing changes.
	blocked := Path(dir)
	if err := os.MkdirAll(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	Record(dir, Entry{When: time.Now()})
	if entries, err := os.ReadDir(blocked); err != nil || len(entries) != 0 {
		t.Fatalf("Record changed something it could not write to: %v, %v", entries, err)
	}
	// A read-only parent is dropped too.
	ro := filepath.Join(t.TempDir(), "ro")
	if err := os.Mkdir(ro, 0o500); err != nil { //nolint:gosec // deliberately unwritable
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(ro, 0o700) }() //nolint:gosec // restoring what the test made
	if os.Geteuid() != 0 {
		Record(ro, Entry{When: time.Now()})
		if _, err := os.Stat(Path(ro)); !os.IsNotExist(err) {
			t.Errorf("a read-only log dir got a file: %v", err)
		}
	}
}

// TestConcurrentLinesAreWhole: 20 writers at once leave 20 intact lines, none
// interleaved or cut (row 11.2's parallel runs).
func TestConcurrentLinesAreWhole(t *testing.T) {
	dir := t.TempDir()
	const n = 20
	filler := strings.Repeat("x", 150)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Record(dir, Entry{When: time.Now(), Cmd: fmt.Sprintf("run %02d %s", i, filler)})
		}()
	}
	wg.Wait()
	data, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != n {
		t.Fatalf("%d lines, want %d", len(lines), n)
	}
	seen := map[string]bool{}
	for _, line := range lines {
		var got map[string]any
		if err := json.Unmarshal([]byte(line), &got); err != nil {
			t.Fatalf("a line was cut or interleaved: %q: %v", line, err)
		}
		if !strings.HasSuffix(got["cmd"].(string), filler) {
			t.Errorf("line lost its end: %q", got["cmd"])
		}
		seen[got["cmd"].(string)] = true
	}
	if len(seen) != n {
		t.Errorf("%d distinct lines, want %d", len(seen), n)
	}
}

// TestCut: the command is one line, and at most 200 bytes, never splitting a
// character.
func TestCut(t *testing.T) {
	for _, tc := range []struct {
		in []string
	}{
		{[]string{"home", "ls"}},
		{[]string{"home", strings.Repeat("é", 150)}}, // 2-byte runes
		{[]string{"home", strings.Repeat("x", 300)}},
	} {
		got := Cut(tc.in)
		if len(got) > cmdLimit {
			t.Errorf("Cut(%d words) length = %d, over %d", len(tc.in), len(got), cmdLimit)
		}
		if strings.ContainsAny(got, "\n\r\t") {
			t.Errorf("Cut left a line break: %q", got)
		}
		if !json.Valid([]byte(fmt.Sprintf("%q", got))) {
			t.Errorf("Cut left invalid UTF-8: %q", got)
		}
	}
	if got := Cut([]string{"a\nb", "c\td"}); got != "a b c d" {
		t.Errorf("Cut with newline and tab = %q, want %q", got, "a b c d")
	}
}

// TestRecordLineIsBounded: a long error and many members still make one line
// below the 4 KB an O_APPEND write may be atomic at (row 11.2's bound), and the
// cut never splits a character.
func TestRecordLineIsBounded(t *testing.T) {
	dir := t.TempDir()
	members := make([]string, 300)
	for i := range members {
		members[i] = strings.Repeat("m", 200) + fmt.Sprint(i)
	}
	Record(dir, Entry{
		When: time.Now(), Cmd: strings.Repeat("c", 300),
		Err:     "bssh: " + strings.Repeat("ü", 100_000),
		Members: members,
	})
	data, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	line := strings.TrimSuffix(string(data), "\n")
	if len(line) >= 4096 {
		t.Fatalf("line is %d bytes, want below 4096", len(line))
	}
	if !json.Valid([]byte(line)) {
		t.Fatalf("line is not valid JSON: %q", line)
	}
}

// TestShortWriteLeavesNoCutLine: a write that stops short (a file-size limit,
// a quota, a full disk) is cut back, so the log never keeps a half line that
// poisons its readers (row 11.2, tests/harness/row-11.2-partial.sh). The limit
// is set on this process by the test itself, as `ulimit -f` does in the
// harness, and restored at once.
func TestShortWriteLeavesNoCutLine(t *testing.T) {
	dir := t.TempDir()
	Record(dir, Entry{When: time.Now(), Cmd: "seed"})
	seed, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	var old syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Skipf("no RLIMIT_FSIZE: %v", err)
	}
	// Ten bytes more than the seed: the next line cannot fit whole.
	lim := syscall.Rlimit{Cur: uint64(len(seed)) + 10, Max: old.Max}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
		t.Skipf("cannot set RLIMIT_FSIZE: %v", err)
	}
	Record(dir, Entry{When: time.Now(), Cmd: strings.Repeat("x", 200)})
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &old); err != nil {
		t.Fatalf("restoring RLIMIT_FSIZE: %v", err)
	}
	got, err := os.ReadFile(Path(dir))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(seed) {
		t.Fatalf("a short write left a cut line: %q, want the seed line %q", got, seed)
	}
}

// TestWho: a terminal, a unit, or another program.
func TestWho(t *testing.T) {
	for _, tc := range []struct {
		in, out  bool
		id, want string
	}{
		{true, true, "", "tty"},
		{true, true, "invocation", "tty"}, // a terminal wins
		{false, false, "invocation", "unit"},
		{true, false, "invocation", "unit"},
		{false, false, "", "other"},
		{true, false, "", "other"},
	} {
		if got := Who(tc.in, tc.out, tc.id); got != tc.want {
			t.Errorf("Who(%v, %v, %q) = %q, want %q", tc.in, tc.out, tc.id, got, tc.want)
		}
	}
}

// TestFirstError: the first "bssh:" line wins, else the first line at all.
func TestFirstError(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		want string
	}{
		{nil, ""},
		{[]string{"\n"}, ""},
		{
			[]string{"ssh: connect to host beta port 22: refused", "bssh: beta is offline\n"},
			"bssh: beta is offline",
		},
		{
			[]string{"mounting beta:/ at /beta", "fuse: bad mount point"},
			"fuse: bad mount point",
		},
		{[]string{"/home $ "}, ""}, // a prompt is not an error
		{[]string{"bssh: one", "bssh: two"}, "bssh: one"},
		// The shell's own errors are unprefixed ("cat: /x: No such file",
		// `"nosuchcmd": no command`): they are why a run failed, so the log
		// keeps the first one after the bssh and tool lines (row 11.1).
		{[]string{"cat: /nope: No such file or directory"}, "cat: /nope: No such file or directory"},
		{[]string{`"nosuchcmd": no command`}, `"nosuchcmd": no command`},
		{[]string{"open /nope/x: no such file or directory"}, "open /nope/x: no such file or directory"},
		{
			[]string{"cat: /nope: No such file or directory", "bssh: beta is offline"},
			"bssh: beta is offline",
		},
		{
			[]string{"cat: /nope: No such file or directory", "ssh: connect to host beta port 22: refused"},
			"ssh: connect to host beta port 22: refused",
		},
		// "bssh: <member> is offline" is a warning: the run's real bssh error
		// comes after it, and the log must keep that one.
		{
			[]string{"bssh: beta is offline\n", "bssh: \"/beta/bin/tail\": no command\n"},
			"bssh: \"/beta/bin/tail\": no command",
		},
		// With nothing else printed, the warning is all there is.
		{[]string{"bssh: router is offline"}, "bssh: router is offline"},
		// A member left out by a failed mount keeps the mount's reason in
		// parentheses (offline.go): it is the same warning, and a successful
		// bare shell that names it must not be logged as an error.
		{
			[]string{"bssh: beta is offline (fusermount3: mount failed: Operation not permitted)"},
			"bssh: beta is offline (fusermount3: mount failed: Operation not permitted)",
		},
		// A later bssh error still wins over it.
		{
			[]string{"bssh: beta is offline (fusermount3: mount failed: Operation not permitted)\n", "bssh: \"/beta/bin/tail\": no command\n"},
			"bssh: \"/beta/bin/tail\": no command",
		},
		// "bssh: BSSH_SKIP names ..." is a notice about the environment, not
		// the command's failure: the command's own error is what the log keeps
		// (the owner's real row: a skipped phone on every run, rc 1 for cat).
		{
			[]string{"bssh: BSSH_SKIP names note3, which is not a machine of home: it is skipped; bssh show home lists them, and unset BSSH_SKIP (env -u BSSH_SKIP) to stop skipping\n", "cat: /no/such/file: No such file or directory\n"},
			"cat: /no/such/file: No such file or directory",
		},
		// Alone, it is not an error at all: nothing failed.
		{[]string{"bssh: BSSH_SKIP names note3, which is not a machine of home: it is skipped; bssh show home lists them, and unset BSSH_SKIP (env -u BSSH_SKIP) to stop skipping"}, ""},
		// "bssh: <cmd>: running on <member>" (design rule 4) says where a
		// command ran, not that it failed: a later bssh error still wins.
		{
			[]string{"bssh: uptime: running on beta\n", "bssh: \"/beta/bin/tail\": no command\n"},
			"bssh: \"/beta/bin/tail\": no command",
		},
		// On a successful run it is the only line; it is kept as a warning,
		// and the check lists it apart rather than as a task.
		{[]string{"bssh: uptime: running on beta"}, "bssh: uptime: running on beta"},
		// The network-named-like-a-member hint (main.go) is where a command
		// ran, not why a run failed: on a successful run it is the only line
		// and must not be reported as an unhandled error (the owner's real
		// rows: `router hostname` x7, rc 0).
		{
			[]string{"bssh: router is both a network and a member of it; a bare command runs in the driver's shell, not on router, and exits with that shell's status: for router, use /router/... or open the shell with bssh router and cd /router"},
			"bssh: router is both a network and a member of it; a bare command runs in the driver's shell, not on router, and exits with that shell's status: for router, use /router/... or open the shell with bssh router and cd /router",
		},
		// A later bssh error still wins over it.
		{
			[]string{"bssh: router is both a network and a member of it; a bare command runs in the driver's shell, not on router, and exits with that shell's status: for router, use /router/... or open the shell with bssh router and cd /router\n", "bssh: \"/router/bin/tail\": no command\n"},
			"bssh: \"/router/bin/tail\": no command",
		},
		// The closing line after the output is the same notice, not an error:
		// alone on a successful run it is kept as a warning, and it never
		// hides the command's own error before it.
		{
			[]string{"bssh: the output above is from this machine's shell, here, not from router: for router, use /router/... or cd /router in a shell"},
			"bssh: the output above is from this machine's shell, here, not from router: for router, use /router/... or cd /router in a shell",
		},
		{
			[]string{"bssh: the output above is from this machine's shell, here, not from router: for router, use /router/... or cd /router in a shell\n", "bssh: \"/router/bin/tail\": no command\n"},
			"bssh: \"/router/bin/tail\": no command",
		},
		// A shell trace from `set -x` ("+ echo hi") is what the shell ran, not
		// an error: the owner's `home set -x; echo hi` was logged as one.
		{[]string{"+ echo hi"}, ""},
		{[]string{"+ echo hi\n", "+ x=1"}, ""},
		// The trace does not hide a real error printed after it.
		{[]string{"+ cat /nope", "cat: /nope: No such file or directory"}, "cat: /nope: No such file or directory"},
	} {
		if got := FirstError(tc.in...); got != tc.want {
			t.Errorf("FirstError(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// A unit or cron job may run with an empty environment: the log still goes to
// the account's state directory instead of failing (row 9.3).
func TestDirWithoutHome(t *testing.T) {
	t.Setenv("BSSH_STATE_DIR", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("HOME", "")
	u, err := user.Current()
	if err != nil || u.HomeDir == "" {
		t.Skipf("no account home: %v", err)
	}
	dir, err := Dir()
	if err != nil || dir != filepath.Join(u.HomeDir, ".local", "state", "bssh") {
		t.Errorf("Dir without HOME = %q, %v; want under %q", dir, err, u.HomeDir)
	}
}
