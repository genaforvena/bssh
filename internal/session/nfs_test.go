package session

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
