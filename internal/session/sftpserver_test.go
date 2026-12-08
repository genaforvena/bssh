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
	// The server serves /, so use a real, existing hidden path and a visible
	// one. /proc is hidden; /etc is not.
	c := sftpPair(t, hideList{"/proc"})
	entries, err := c.ReadDir("/")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() == "proc" {
			t.Fatal("ReadDir(/) shows the hidden /proc")
		}
	}
	if _, err := c.Stat("/proc/self"); !os.IsNotExist(err) {
		t.Fatalf("Stat(/proc/self) = %v; want not exist", err)
	}
	if _, err := c.Open("/proc/self/status"); !os.IsNotExist(err) {
		t.Fatalf("Open(/proc/self/status) = %v; want not exist", err)
	}
	if _, err := c.Create("/proc/bssh-test"); !os.IsNotExist(err) {
		t.Fatalf("Create(/proc/bssh-test) = %v; want not exist", err)
	}
	// A path that only reaches the hidden tree after cleaning is hidden too.
	if _, err := c.Stat("/etc/../proc/self"); !os.IsNotExist(err) {
		t.Fatalf("Stat(/etc/../proc/self) = %v; want not exist", err)
	}
	if _, err := c.Stat("/etc/hostname"); err != nil {
		t.Fatalf("Stat(/etc/hostname) = %v; want it visible", err)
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
