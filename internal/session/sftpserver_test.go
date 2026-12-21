package session

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
)

// sftpPair serves this machine's tree over an in-memory connection and returns
// a client on the other end.
func sftpPair(t *testing.T, hide hideList) *sftp.Client {
	t.Helper()
	server, client := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = serveSFTP(server, hide)
	}()
	c, err := sftp.NewClientPipe(client, client)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Close()
		<-done
	})
	return c
}

func TestSFTPHidesMemberMounts(t *testing.T) {
	// The server serves /, so the tree under test is a temp directory with a
	// hidden member and a visible one. Using /proc and /etc would make the
	// test depend on the host: a mount at / that answers EIO (a dead FUSE
	// mount) makes the client's lstat of it fail inside ReadDir(/).
	dir := t.TempDir()
	hidden := filepath.Join(dir, "hidden")
	visible := filepath.Join(dir, "visible")
	for _, d := range []string{hidden, visible} {
		if err := os.Mkdir(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(hidden, "secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	c := sftpPair(t, hideList{hidden})
	entries, err := c.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "hidden" {
			t.Fatal("ReadDir shows the hidden member")
		}
	}
	if _, err := c.Stat(filepath.Join(hidden, "secret")); !os.IsNotExist(err) {
		t.Fatalf("Stat(hidden/secret) = %v; want not exist", err)
	}
	if _, err := c.Open(filepath.Join(hidden, "secret")); !os.IsNotExist(err) {
		t.Fatalf("Open(hidden/secret) = %v; want not exist", err)
	}
	if _, err := c.Create(filepath.Join(hidden, "bssh-test")); !os.IsNotExist(err) {
		t.Fatalf("Create(hidden/bssh-test) = %v; want not exist", err)
	}
	// A path that only reaches the hidden tree after cleaning is hidden too.
	if _, err := c.Stat(visible + "/../hidden/secret"); !os.IsNotExist(err) {
		t.Fatalf("Stat(visible/../hidden/secret) = %v; want not exist", err)
	}
	if _, err := c.Stat(visible); err != nil {
		t.Fatalf("Stat(visible) = %v; want it visible", err)
	}
}

func TestSFTPWritesThrough(t *testing.T) {
	dir := t.TempDir()
	// The handler serves /, so this test uses a path under the real tree.
	name := filepath.Join(os.TempDir(), "bssh-sftp-"+filepath.Base(dir))
	t.Cleanup(func() { _ = os.Remove(name) })
	c := sftpPair(t, nil)
	f, err := c.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(f, "hi"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(name); err != nil || string(data) != "hi" {
		t.Fatalf("real file = %q, %v; want hi", data, err)
	}
	if err := c.Chmod(name, 0o600); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("chmod = %v, %v; want 0600", info, err)
	}
}

func TestSFTPNoEscapeThroughLinks(t *testing.T) {
	// The view hides /proc under hideList{"/proc"}. A member must not read it
	// through a link whose name is outside the hidden tree: the target is
	// resolved by the kernel, after check looked only at the link's own path.
	dir := t.TempDir()
	_ = os.Symlink("/proc/self", filepath.Join(dir, "into-proc"))
	c := sftpPair(t, hideList{"/proc"})
	if _, err := c.Stat(filepath.Join(dir, "into-proc", "status")); !os.IsNotExist(err) {
		t.Fatalf("Stat(link/status) = %v; want not exist", err)
	}
	if _, err := c.Open(filepath.Join(dir, "into-proc", "status")); !os.IsNotExist(err) {
		t.Fatalf("Open(link/status) = %v; want not exist", err)
	}
	// Rename across the hidden tree: neither side may be hidden.
	if err := c.Rename("/etc/hostname", "/proc/bssh-moved"); !os.IsNotExist(err) {
		t.Fatalf("Rename(visible, hidden) = %v; want not exist", err)
	}
	// A link created into a hidden tree is refused on the link path.
	if err := c.Symlink("/proc/self", "/tmp/bssh-test-link"); !os.IsNotExist(err) {
		t.Fatalf("Symlink(/proc/self, /tmp/bssh-test-link) = %v; want not exist", err)
	}
	_ = os.Remove("/tmp/bssh-test-link")
}

// A dangling link at the leaf: its target does not exist yet, but creating
// through the link creates it. The link's own parent is visible, so only the
// link's target says the write would land in the hidden tree.
func TestSFTPNoCreateThroughADanglingLinkIntoAHiddenTree(t *testing.T) {
	dir := t.TempDir()
	hidden := filepath.Join(dir, "hidden")
	if err := os.Mkdir(hidden, 0o750); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(hidden, "made"), link); err != nil {
		t.Fatal(err)
	}
	c := sftpPair(t, hideList{hidden})
	if f, err := c.Create(link); !os.IsNotExist(err) {
		if err == nil {
			_ = f.Close()
		}
		t.Fatalf("Create(dangling link) = %v; want not exist", err)
	}
	if _, err := os.Stat(filepath.Join(hidden, "made")); err == nil {
		t.Fatal("a file was created in the hidden tree through a dangling link")
	}
	// A dangling link to a visible path still works: the check follows the
	// link rather than refusing every dangling one.
	ok := filepath.Join(dir, "dangling-ok")
	out := filepath.Join(dir, "outside")
	if err := os.Symlink(out, ok); err != nil {
		t.Fatal(err)
	}
	f, err := c.Create(ok)
	if err != nil {
		t.Fatalf("Create(dangling link to a visible path) = %v", err)
	}
	_ = f.Close()
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("the visible target was not created: %v", err)
	}
}
