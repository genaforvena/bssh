package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/hanwen/go-fuse/v2/fuse"
	"mvdan.cc/sh/v3/expand"

	"github.com/genaforvena/bssh/internal/netfile"
)

// A member that never answers must be cut with an error naming it, not hang
// the session (row 10.5): the runner turns a killed ssh into a stallError,
// and one call on the member is bounded by stallLimit.
func TestLightStallGivesUp(t *testing.T) {
	l := &lightFS{name: "beta"}
	ctx, cancel := l.ctx()
	defer cancel()
	if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > stallLimit {
		t.Fatalf("lightFS.ctx deadline = %v, %v; want about %s", deadline, ok, stallLimit)
	}

	// A stub ssh that never answers, on PATH: the runner starts it as it
	// would the real ssh, and the context kills it.
	dir := t.TempDir()
	stub := filepath.Join(dir, "ssh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexec sleep 600\n"), 0o755); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	run := lightRunner(netfile.Machine{Name: "beta", Host: "unused"})
	short, stop := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer stop()
	start := time.Now()
	_, _, err := run(short, []string{"ls"}, nil)
	var stall *stallError
	if !errors.As(err, &stall) {
		t.Fatalf("err = %v, want a stallError", err)
	}
	if !strings.Contains(err.Error(), "beta") {
		t.Errorf("error %q does not name the member", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("the stall took %s, want about 200ms", took)
	}
}

// A listing is one round trip (row 10.9): every name, its kind, size and
// time come from one command, not one command per name, and a lookup after
// the listing sends nothing.
func TestReaddirOneRoundTrip(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "ssh")
	// The member's listing: TYPE SIZE MTIME X NAMELEN NAME, a directory, a
	// file, a link, an executable, and a name with a space.
	script := "#!/bin/sh\necho run >> " + filepath.Join(dir, "calls") +
		"\nprintf 'd 4096 100 - 3 sub\\nf 12 101 - 4 file\\nl 7 102 - 4 link\\nf 9 104 x 3 bin\\nf 3 103 - 3 a b\\n'\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	l := &lightFS{name: "beta", run: lightRunner(netfile.Machine{Name: "beta", Host: "unused"})}
	n := &lightNode{fs: l, path: "/etc"}
	stream, errno := n.Readdir(context.Background())
	if errno != 0 {
		t.Fatalf("Readdir errno = %v", errno)
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(calls), "run"); got != 1 {
		t.Errorf("Readdir ran %d commands for 4 names, want 1", got)
	}
	want := []fuse.DirEntry{
		{Name: "sub", Mode: fuse.S_IFDIR},
		{Name: "file", Mode: fuse.S_IFREG},
		{Name: "link", Mode: fuse.S_IFLNK},
		{Name: "bin", Mode: fuse.S_IFREG},
		{Name: "a b", Mode: fuse.S_IFREG},
	}
	for i, w := range want {
		if !stream.HasNext() {
			t.Fatalf("entry %d missing, want %v", i, w)
		}
		e, errno := stream.Next()
		if errno != 0 {
			t.Fatalf("entry %d: errno = %v", i, errno)
		}
		if e.Name != w.Name || e.Mode != w.Mode {
			t.Errorf("entry %d = %s mode %o, want %s mode %o", i, e.Name, e.Mode, w.Name, w.Mode)
		}
	}
	if stream.HasNext() {
		t.Errorf("more entries than %d", len(want))
	}

	// The same directory is listed once per session: the second listing
	// comes from the cache and sends nothing to the member.
	if _, errno := n.Readdir(context.Background()); errno != 0 {
		t.Fatalf("second Readdir errno = %v", errno)
	}
	if calls, _ := os.ReadFile(filepath.Join(dir, "calls")); strings.Count(string(calls), "run") != 1 {
		t.Errorf("listing the same directory twice ran %d commands, want 1", strings.Count(string(calls), "run"))
	}

	// A lookup of a listed name comes from the listing too, with the size a
	// read needs: a client walking the tree costs one command per directory.
	for _, tt := range []struct {
		path string
		mode uint32
		size uint64
	}{
		{"/etc/sub", syscall.S_IFDIR | 0o555, 4096},
		{"/etc/file", syscall.S_IFREG | 0o444, 12},
		// An executable keeps its execute bit: ls -l and PATH lookup
		// must see it as runnable, not as a plain read-only file.
		{"/etc/bin", syscall.S_IFREG | 0o555, 9},
	} {
		a, err := l.attr(tt.path)
		if err != nil {
			t.Fatalf("attr(%s) = %v", tt.path, err)
		}
		if a.mode != tt.mode || a.size != tt.size {
			t.Errorf("attr(%s) = %o size %d, want %o size %d", tt.path, a.mode, a.size, tt.mode, tt.size)
		}
	}
	if calls, _ := os.ReadFile(filepath.Join(dir, "calls")); strings.Count(string(calls), "run") != 1 {
		t.Errorf("lookups after the listing ran %d commands, want 1 in all", strings.Count(string(calls), "run"))
	}
}

// localRunner runs a member command in this test's own shell, so the
// listing command can be exercised against a real directory.
func localRunner(ctx context.Context, argv []string, _ []byte) ([]byte, int, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", argv[0])
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return out.Bytes(), exit.ExitCode(), nil
	}
	if err != nil {
		return out.Bytes(), -1, err
	}
	return out.Bytes(), 0, nil
}

// A directory holding a fifo must not poison the member (row 10.9): the
// listing and stat learn each name's kind, size and time without opening a
// name, so a fifo with no writer cannot block for the whole stallLimit.
func TestListingNeverOpensAName(t *testing.T) {
	dir := t.TempDir()
	pipe := filepath.Join(dir, "pipe")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other"), []byte("hello"), 0o644); err != nil { //nolint:gosec // a test fixture, not a secret
		t.Fatal(err)
	}
	l := &lightFS{name: "beta", run: localRunner}
	start := time.Now()
	entries, err := l.readdir(dir)
	if err != nil {
		t.Fatalf("readdir = %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("listing a directory with a fifo took %s: a name was opened", took)
	}
	names := map[string]bool{}
	for _, e := range entries {
		names[e.name] = true
	}
	for _, want := range []string{"pipe", "other"} {
		if !names[want] {
			t.Errorf("listing misses %q: %+v", want, entries)
		}
	}
	start = time.Now()
	if _, err := l.stat(pipe); err != nil {
		t.Fatalf("stat(fifo) = %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("stat of a fifo took %s: the name was opened", took)
	}
}

// The read command must return exactly the bytes at off, whatever the offset
// does to the block boundary: dd seeks by whole blocks, then the extra bytes
// are dropped. A wrong skip drops nothing or reads past the end.
func TestReadArgvBytes(t *testing.T) {
	data := make([]byte, 200<<10)
	for i := range data {
		data[i] = byte(i * 7)
	}
	p := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatal(err)
	}
	const block = 64 << 10
	for _, c := range []struct{ off, size int }{
		{0, 1},
		{1, 10},
		{block - 1, 2},
		{block, block},
		{block + 123, block + 7},
		{2*block - 5, 3 * block},
		{len(data) - 1, 1},
		{len(data), 10},
	} {
		argv := readArgv(p, int64(c.off), c.size)
		out, err := exec.Command("sh", "-c", argv[0]).Output()
		if err != nil {
			t.Fatalf("off=%d size=%d: %v", c.off, c.size, err)
		}
		want := data[c.off:min(c.off+c.size, len(data))]
		if !bytes.Equal(out, want) {
			t.Errorf("off=%d size=%d: got %d bytes, want %d", c.off, c.size, len(out), len(want))
		}
	}
}

// A member failure reaches the kernel only as an errno ("I/O error"), so the
// reason must be written where a person can read it: the holder's log. A
// missing path is not a failure and must stay quiet (row 10.5).
func TestFuseErrnoNamesTheMember(t *testing.T) {
	n := &lightNode{fs: &lightFS{name: "beta"}, path: "/beta"}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = w
	got := n.fuseErrno(&stallError{member: "beta"})
	os.Stderr = old
	_ = w.Close()
	out, _ := io.ReadAll(r)
	if got != syscall.EIO {
		t.Errorf("errno = %v, want EIO", got)
	}
	if !strings.Contains(string(out), "beta") || !strings.Contains(string(out), "no answer") {
		t.Errorf("stderr = %q, want it to name beta and the stall", out)
	}

	os.Stderr = w
	if got := n.fuseErrno(os.ErrNotExist); got != syscall.ENOENT {
		t.Errorf("errno for a missing path = %v, want ENOENT", got)
	}
	os.Stderr = old
	out, _ = io.ReadAll(r)
	if len(out) != 0 {
		t.Errorf("stderr = %q for a missing path, want nothing", out)
	}
}

// Row 10.8: a session that never touches a light member takes no mount for
// it, and a path under it mounts it once. acquireMount is replaced, so no
// FUSE mount or holder process runs here.
func TestLazyLightMountsOnFirstAccess(t *testing.T) {
	var acquired []string
	orig := mountForTest
	mountForTest = func(point string, args []string) (*sharedMount, error) {
		acquired = append(acquired, point+" "+strings.Join(args, " "))
		return &sharedMount{point: point}, nil
	}
	defer func() { mountForTest = orig }()

	dir := t.TempDir()
	s := &session{opts: Options{Log: io.Discard}}
	point := filepath.Join(dir, "beta")
	beta := &lazyMember{m: netfile.Machine{Name: "beta", Host: "beta", Kind: netfile.Light}, point: point}
	beta.reachOnce.Do(func() { beta.reach = reachable }) // the member answers
	s.lazy = map[string]*lazyMember{"beta": beta}
	// An untouched session, and a path outside the member, take nothing.
	if err := s.lazyAt(filepath.Join(dir, "unrelated")); err != nil {
		t.Fatal(err)
	}
	if len(acquired) != 0 {
		t.Fatalf("acquired %v before any access to /beta", acquired)
	}
	// The first access mounts it; a second path under it reuses the mount.
	for _, p := range []string{point + "/etc/hostname", point + "/tmp"} {
		if err := s.lazyAt(p); err != nil {
			t.Fatal(err)
		}
	}
	if len(acquired) != 1 || acquired[0] != point+" light beta SSH beta" {
		t.Fatalf("acquired %v, want exactly one light SSH mount of beta at %s", acquired, point)
	}
	if fi, err := os.Stat(point); err != nil || !fi.IsDir() {
		t.Fatalf("mount point %s: %v, %v", point, fi, err)
	}
}

// A light member whose ssh answers but whose /<name> is a dead mount -- a
// FUSE mount whose commands all stall, left by an earlier session -- must not
// be called "offline": the member is reachable, nothing about it is offline,
// and the fix is to unmount. The owner hit this on the real router, mounted
// for a day by a holder that never answered: every /router access said
// "router is offline", and `bssh router uptime` worked at the same time.
func TestLazyLightOnDeadMountSaysUnmount(t *testing.T) {
	// A stat that fails with something else than ENOENT is what a dead FUSE
	// mount answers (EIO): a point under a regular file gives ENOTDIR, the
	// same "there but unusable" the real mount gave. The FUSE side is
	// stubbed: mountForTest records any mount taken.
	file := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	point := filepath.Join(file, "beta")
	if !deadMount(point) {
		t.Fatal("a path under a regular file is not seen as a dead mount")
	}
	var acquired []string
	orig := mountForTest
	mountForTest = func(point string, _ []string) (*sharedMount, error) {
		acquired = append(acquired, point)
		return &sharedMount{point: point}, nil
	}
	defer func() { mountForTest = orig }()

	s := &session{opts: Options{Log: io.Discard}, offline: map[string]bool{}}
	beta := &lazyMember{m: netfile.Machine{Name: "beta", Host: "beta", Kind: netfile.Light}, point: point}
	beta.reachOnce.Do(func() { beta.reach = reachable }) // ssh answers; the mount does not
	s.lazy = map[string]*lazyMember{"beta": beta}
	err := s.lazyAt(point + "/locked/x")
	if err == nil || !strings.Contains(err.Error(), "mounted but not answering") {
		t.Fatalf("a path under a dead mount = %v, want the dead mount line", err)
	}
	if strings.Contains(err.Error(), "is offline") {
		t.Errorf("a reachable member on a dead mount was called offline: %v", err)
	}
	if len(acquired) != 0 {
		t.Errorf("a new mount was taken over a dead one: %v", acquired)
	}
}

// The dial can fail while a dead mount is what a path actually meets: the
// member's ssh was cut by the session's short probe, but /<name> is a mount
// left behind by a holder that never answered. Saying "offline" there sends
// the person to wait for a machine that is not the failure; the mount is, and
// the fix is to unmount it. The owner saw this on the real router
// (2026-12-20): `ls /router` was EIO while every command said offline.
func TestLazyLightDeadMountWinsOverAFailedDial(t *testing.T) {
	file := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	point := filepath.Join(file, "beta")
	orig := mountForTest
	var acquired []string
	mountForTest = func(point string, _ []string) (*sharedMount, error) {
		acquired = append(acquired, point)
		return &sharedMount{point: point}, nil
	}
	defer func() { mountForTest = orig }()

	s := &session{opts: Options{Log: io.Discard}, offline: map[string]bool{}}
	beta := &lazyMember{m: netfile.Machine{Name: "beta", Host: "beta", Kind: netfile.Light}, point: point}
	beta.reachOnce.Do(func() { beta.reach = offline }) // the probe did not answer
	s.lazy = map[string]*lazyMember{"beta": beta}
	err := s.lazyAt(point + "/locked/x")
	if err == nil || !strings.Contains(err.Error(), "mounted but not answering") {
		t.Fatalf("a path under a dead mount with a failed dial = %v, want the dead mount line", err)
	}
	if strings.Contains(err.Error(), "is offline") {
		t.Errorf("a dead mount was called offline: %v", err)
	}
	if len(acquired) != 0 {
		t.Errorf("a new mount was taken over a dead one: %v", acquired)
	}
}

// Row 9.1 and 10.8: a command that succeeds says nothing about a member it
// never used. A light member is dialed on first touch, but the dial alone is
// not a use: `home mkdir -p ~/x` ran fine while the real router was asleep and
// still logged "bssh: router is offline" (rc 0), which the usage check read as
// a failure of the owner's own command.
func TestUntouchedLazyMemberIsNotNamed(t *testing.T) {
	var errOut bytes.Buffer
	s := &session{opts: Options{Err: &errOut, Log: io.Discard}, offline: map[string]bool{}}
	beta := &lazyMember{m: netfile.Machine{Name: "beta", Host: "192.0.2.1", Kind: netfile.Light}, point: filepath.Join(t.TempDir(), "beta")}
	beta.reachOnce.Do(func() { beta.reach = offline }) // the member does not answer
	s.lazy = map[string]*lazyMember{"beta": beta}
	if err := s.lazyAt(filepath.Join(t.TempDir(), "unrelated")); err != nil {
		t.Fatalf("a path outside the member: %v", err)
	}
	if errOut.Len() != 0 {
		t.Fatalf("an untouched member was named: %q", errOut.String())
	}
	if err := s.lazyAt(beta.point + "/etc"); err == nil || err.Error() != "beta is offline" {
		t.Fatalf("a path under the sleeping member = %v, want beta is offline", err)
	}
	if errOut.Len() != 0 {
		t.Fatalf("lazyAt named the member itself (%q), want the caller to print the failing line (#434)", errOut.String())
	}
}

// Row 10.8: a bare name reaches a light member only through a PATH entry
// under its mount (one ssh, no mount); a path without it is never dialed.
func TestBareNameOnLightNeedsNoMount(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "hello"), []byte("#!/bin/sh\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(bin, "hello"), 0o700); err != nil { //nolint:gosec // a test binary must be executable to be found in PATH
		t.Fatal(err)
	}
	m := member{name: "beta", point: "/beta", host: "beta", light: true}
	s := &session{net: &netfile.Network{Machines: []netfile.Machine{
		{Name: "alpha", Host: "local", Kind: netfile.Local},
	}}}
	// PATH holds no entry under /beta: the light member is not asked, so a
	// bare name costs no ssh (a dial to the unreachable host would be slow).
	if s.hasExec(m, "/beta", expand.ListEnviron("PATH="+bin), "hello") {
		t.Fatal("a bare name was found on a light member outside its PATH")
	}
	if !pathHas("/beta/bin:/usr/bin", "/beta") || pathHas("/usr/bin", "/beta") {
		t.Fatal("pathHas does not follow a member's mount point")
	}
	m.light = false
	m.point = ""
	if !s.hasExec(m, "/", expand.ListEnviron("PATH="+bin), "hello") {
		t.Fatal("a local bare name in PATH was not found")
	}
}

// Row 10.8: a bare name in a directory under a light member runs there even
// when PATH has no entry under the mount: the current directory is on the
// member, so its own PATH decides. A command outside the member is not dialed.
func TestBareNameInLightCwdRunsThere(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "ssh")
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	s := &session{net: &netfile.Network{
		Name: "home",
		Machines: []netfile.Machine{
			{Name: "alpha", Host: "local", Kind: netfile.Local},
			{Name: "beta", Host: "unused", Kind: netfile.Light},
		},
	}}
	env := expand.ListEnviron("PATH=" + dir + ":/usr/bin:/bin")
	m, ok := s.commandMachine("/beta/etc", env, "hello")
	if !ok || m.name != "beta" {
		t.Fatalf("bare name in /beta/etc = %v, %v; want beta", m.name, ok)
	}
	if m, ok := s.commandMachine("/etc", env, "hello"); ok {
		t.Fatalf("bare name outside /beta ran on %s; want no member", m.name)
	}
}

// Row 10.8: the lookup on a light member translates a PATH entry under the
// driver's mount (/<name>/...) to the member's own path, since the member
// has no /<name> directory.
func TestExecOnLightTranslatesMountPaths(t *testing.T) {
	dir := t.TempDir()
	calls := filepath.Join(dir, "argv")
	stub := filepath.Join(dir, "ssh")
	script := "#!/bin/sh\nfor a in \"$@\"; do last=$a; done\nprintf '%s\\n' \"$last\" > " + calls + "\nexit 1\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	m := member{name: "beta", point: "/beta", host: "unused", light: true}
	s := &session{}
	if s.execOnLight(m, "/beta/bin", "/beta/bin:/usr/bin", "hello") {
		t.Fatal("execOnLight found a name the stub ssh refused")
	}
	got, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	line := string(got)
	if strings.Contains(line, "/beta/") {
		t.Errorf("lookup on the member names the driver path: %s", line)
	}
	if !strings.Contains(line, "'/bin'") || !strings.Contains(line, "'/usr/bin'") {
		t.Errorf("lookup does not search /bin and /usr/bin on the member: %s", line)
	}
}

// Row 10.8: execOnLight asks the member's own shell about every PATH entry,
// not just the first one: the lookup script splits PATH on : at a space each
// entry is quoted, so a quoted list would be one word "/a:/b" and a name in
// the second directory would never be found. A stand-in ssh there is a plain
// sh, so this is the real script, run locally.
func TestExecOnLightSplitsPath(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "hello"), []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // a stub program must be executable
		t.Fatal(err)
	}
	path := filepath.Join(dir, "empty") + string(os.PathListSeparator) + bin
	ssh := "#!/bin/sh\nwhile [ $# -gt 0 ]; do case $1 in -o) shift 2 ;; *) shift; break ;; esac; done\nexec sh -c \"$*\"\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(ssh), 0o700); err != nil { //nolint:gosec // a stand-in ssh must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	m := member{name: "beta", point: "/beta", host: "beta", light: true}
	s := &session{}
	if !s.execOnLight(m, "/", path, "hello") {
		t.Fatalf("execOnLight did not find hello in the second PATH entry %s", path)
	}
	if s.execOnLight(m, "/", path, "nope") {
		t.Fatal("execOnLight found a name that is in no PATH entry")
	}
}
