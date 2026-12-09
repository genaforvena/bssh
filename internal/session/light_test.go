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
