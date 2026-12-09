package session

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	nfsclient "github.com/willscott/go-nfs-client/nfs"
	"github.com/willscott/go-nfs-client/nfs/rpc"
)

func TestViewHidesMembersAndWritesThrough(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"alpha", "beta", "alphabet"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	v := newView(root, []string{"alpha", "beta"})
	list, err := v.ReadDir("/")
	if err != nil || len(list) != 1 || list[0].Name() != "alphabet" {
		t.Fatalf("ReadDir = %v, %v; want only alphabet", list, err)
	}
	for _, name := range []string{"alpha", "/beta/x", "alphabet/../alpha"} {
		if _, err := v.Lstat(name); !os.IsNotExist(err) {
			t.Fatalf("Lstat(%q) = %v; want not exist", name, err)
		}
	}
	f, err := v.Create("alphabet/new")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(f, "hi"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := v.Chmod("alphabet/new", 0o700); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(root, "alphabet", "new"))
	if err != nil || info.Size() != 2 || info.Mode().Perm() != 0o700 {
		t.Fatalf("real file = %v, %v", info, err)
	}
}

func TestNFSScriptUnmountsWhenInputEnds(t *testing.T) {
	s := nfsMountScript("/alpha", 40001)
	for _, want := range []string{"port=40001,mountport=40001", "trap 'sync; umount -f /alpha;", "cat >/dev/null"} {
		if !strings.Contains(s, want) {
			t.Fatalf("script lacks %q:\n%s", want, s)
		}
	}
}

func TestNFSGrantsOneMount(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	listener, err := serveNFS(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	mount := func() (*nfsclient.Target, error) {
		c, err := rpc.DialTCP(listener.Addr().Network(), listener.Addr().String(), false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(c.Close)
		return (&nfsclient.Mount{Client: c}).Mount("/", rpc.AuthNull)
	}
	first, err := mount()
	if err != nil {
		t.Fatalf("first mount: %v", err)
	}
	if _, _, err := first.Lookup("file"); err != nil {
		t.Fatalf("lookup through the first mount: %v", err)
	}
	if _, err := mount(); err == nil {
		t.Fatal("a second mount was granted")
	}
}

func TestNFSReadsCreatesChmodsRenames(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "old"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	listener, err := serveNFS(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	c, err := rpc.DialTCP(listener.Addr().Network(), listener.Addr().String(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	target, err := (&nfsclient.Mount{Client: c}).Mount("/", rpc.AuthNull)
	if err != nil {
		t.Fatal(err)
	}
	f, err := target.Open("old")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(f)
	if err != nil || string(got) != "hello" {
		t.Fatalf("read old = %q, %v; want hello", got, err)
	}
	_ = f.Close()
	w, err := target.OpenFile("new", 0o640)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("world")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "new")); err != nil || string(data) != "world" {
		t.Fatalf("real new = %q, %v; want world", data, err)
	}
	if err := target.Setattr("new", nfsclient.Sattr3{Mode: nfsclient.SetMode{SetIt: true, Mode: 0o600}}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(root, "new")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("chmod new = %v, %v; want 0600", info, err)
	}
	if err := target.Rename("new", "renamed"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "new")); !os.IsNotExist(err) {
		t.Fatalf("new still exists after rename: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, "renamed")); err != nil || string(data) != "world" {
		t.Fatalf("real renamed = %q, %v; want world", data, err)
	}
}

func TestNFSKeepsRefusingMounts(t *testing.T) {
	listener, err := serveNFS(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	mount := func() error {
		c, err := rpc.DialTCP(listener.Addr().Network(), listener.Addr().String(), false)
		if err != nil {
			return err
		}
		defer c.Close()
		_, err = (&nfsclient.Mount{Client: c}).Mount("/", rpc.AuthNull)
		return err
	}
	if err := mount(); err != nil {
		t.Fatalf("first mount: %v", err)
	}
	// The port stays open to lookers; every mount after the first is refused,
	// not just the second.
	for i := range 5 {
		if err := mount(); err == nil {
			t.Fatalf("mount %d after the first was granted", i+2)
		}
	}
}

func TestNFSOneWinnerAmongConcurrentMounts(t *testing.T) {
	listener, err := serveNFS(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	addr := listener.Addr().String()
	results := make(chan error, 8)
	for range 8 {
		go func() {
			c, err := rpc.DialTCP("tcp", addr, false)
			if err != nil {
				results <- err
				return
			}
			defer c.Close()
			_, err = (&nfsclient.Mount{Client: c}).Mount("/", rpc.AuthNull)
			results <- err
		}()
	}
	granted := 0
	for range 8 {
		if err := <-results; err == nil {
			granted++
		}
	}
	if granted != 1 {
		t.Fatalf("%d of 8 concurrent mounts were granted; want exactly 1", granted)
	}
}

func TestNFSNoEscapeThroughLinks(t *testing.T) {
	// hide names a session mount under root. A link whose own name is outside
	// that tree must not reach it: the NFS client resolves links on the server.
	root := t.TempDir()
	for _, dir := range []string{"alpha", "visible"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "alpha", "secret"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../alpha", filepath.Join(root, "visible", "into")); err != nil {
		t.Fatal(err)
	}
	listener, err := serveNFS(root, []string{"alpha"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	c, err := rpc.DialTCP(listener.Addr().Network(), listener.Addr().String(), false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	target, err := (&nfsclient.Mount{Client: c}).Mount("/", rpc.AuthNull)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := target.Lookup("visible/into/secret"); err == nil {
		t.Fatal("a link outside the hidden tree read into it")
	}
	if _, _, err := target.Lookup("alpha/secret"); err == nil {
		t.Fatal("a hidden path was readable")
	}
}

func TestViewMetadataStaysInsideRoot(t *testing.T) {
	// A link out of the served tree must not let chmod or chtimes change the
	// target: the bound filesystem refuses it, as it does for stat.
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}
	v := newView(root, nil)
	if err := v.Chmod("link/secret", 0o777); err == nil {
		t.Fatal("Chmod through a link outside the root succeeded")
	}
	if err := v.Chtimes("link/secret", time.Now(), time.Now()); err == nil {
		t.Fatal("Chtimes through a link outside the root succeeded")
	}
	info, err := os.Stat(secret)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("outside file = %v, %v; want mode 0600 untouched", info, err)
	}
}

func TestNFSStopsWithListener(t *testing.T) {
	// stop() closes the listener; the member must then lose the service,
	// like the session ending.
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	listener, err := serveNFS(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	if c, err := rpc.DialTCP("tcp", addr, false); err == nil {
		defer c.Close()
		if _, err := (&nfsclient.Mount{Client: c}).Mount("/", rpc.AuthNull); err == nil {
			t.Fatal("a mount was granted after the server stopped")
		}
	}
}
