package session

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/genaforvena/bssh/internal/netfile"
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

// TestLastLine: the member's last words reach the failure line; silence and
// trailing blank lines add nothing.
func TestLastLine(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"\n \n", ""},
		{"mount_nfs: /alpha: Permission denied\n", "mount_nfs: /alpha: Permission denied"},
		{"ssh: connect to host beta port 22: Connection refused\nwarning: x\n\n", "warning: x"},
	}
	for _, c := range cases {
		if got := lastLine(c.in); got != c.want {
			t.Errorf("lastLine(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestMountBackFailedSaysWhatHappened: the failure names the member and the
// point, keeps the member's own last words, and never leaves a bare "EOF".
func TestMountBackFailedSaysWhatHappened(t *testing.T) {
	same := func(err error, want string) {
		t.Helper()
		if err.Error() != want {
			t.Errorf("got %q, want %q", err, want)
		}
	}
	same(mountBackFailed("me@beta", "/alpha", io.EOF, "mount_nfs: /alpha: Permission denied\n"),
		"me@beta: mounting this machine at /alpha failed: EOF: mount_nfs: /alpha: Permission denied")
	same(mountBackFailed("me@beta", "/alpha", io.EOF, ""),
		"me@beta: mounting this machine at /alpha failed: the connection to it ended before the mount appeared (its error is above; bssh show alpha says whether it is reachable and joined)")
	same(mountBackFailed("me@beta", "/alpha", fmt.Errorf("unexpected output %q", "x\n"), ""),
		`me@beta: mounting this machine at /alpha failed: unexpected output "x\n"`)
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

func TestViewMetadataUnderRootSlash(t *testing.T) {
	// The NFS server serves "/" (the session hides names below it), so every
	// absolute path must count as inside. A prefix check on "/"+separator
	// ("//") refused them all and broke chmod and touch through the mount.
	f := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(f, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	v := newView("/", nil)
	if err := v.Chmod(f, 0o640); err != nil {
		t.Fatalf("Chmod(%q) under root / = %v; want nil", f, err)
	}
	if err := v.Chtimes(f, time.Now(), time.Now()); err != nil {
		t.Fatalf("Chtimes(%q) under root / = %v; want nil", f, err)
	}
	if info, err := os.Stat(f); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("file = %v, %v; want mode 0640", info, err)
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

func TestDarwinMemberMountsOverNFS(t *testing.T) {
	// Row 6.0b: a member that reports Darwin is mounted with mount_nfs over
	// the ssh tunnel, and no Linux-only command runs on it. The ssh stand-in
	// records what bssh asks of the member; PATH puts it first for both.
	//
	// Not parallel: the mount holder's paths are one directory per user
	// (/tmp/bssh-mounts-UID), so two of these tests at once share a point
	// and their holders race.
	dir := t.TempDir()
	log := filepath.Join(dir, "cmds")
	script := "#!/bin/sh\necho ssh \"$@\" >> " + log + "\n" +
		"case \"$*\" in\n" +
		"*\" uname -s\") echo Darwin;;\n" +
		"*\"mount_nfs -o\"*) echo bssh-mounted; cat >/dev/null; echo bssh-unmounted;;\n" +
		"*) echo \"stand-in: $*\" >&2; exit 1;;\n" +
		"esac\n"
	stub := filepath.Join(dir, "ssh")
	if err := os.WriteFile(stub, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stub, 0o755); err != nil { //nolint:gosec // a test stub must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"},
		{Name: "beta", Host: "beta", Kind: netfile.SSH},
	}}
	var errb bytes.Buffer
	s := &session{net: n, opts: Options{Err: &errb, Log: &errb}}
	if err := s.mountBack(); err != nil {
		t.Fatalf("mountBack = %v\n%s", err, errb.String())
	}
	s.unmountAll()
	asked, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	mount := strings.Index(string(asked), "mount_nfs -o vers=3")
	if mount < 0 {
		t.Fatalf("the Darwin member was not mounted with mount_nfs:\n%s", asked)
	}
	for _, linuxOnly := range []string{"mountpoint", "fusermount"} {
		if strings.Contains(string(asked), linuxOnly) {
			t.Errorf("%s ran on the Darwin member:\n%s", linuxOnly, asked)
		}
	}
	forward := regexp.MustCompile(`ssh -o ControlPath=none -o ExitOnForwardFailure=yes -R 127\.0\.0\.1:(\d+):127\.0\.0\.1:\d+ beta `).FindStringSubmatch(string(asked))
	if forward == nil {
		t.Fatalf("the mount did not go through an ssh reverse forward to beta:\n%s", asked)
	}
	// The tunnel's remote port is the one mount_nfs is told to use: a
	// different port would mount nothing.
	if !strings.Contains(string(asked)[mount:], "port="+forward[1]+",mountport="+forward[1]+",") {
		t.Errorf("mount_nfs does not use the forwarded port %s:\n%s", forward[1], asked)
	}
}

// TestRefusedKeyAtMountBackNamesJoin is row 9.3's phase C as a unit: beta's
// key was removed, so the probe that asks whether it is Darwin is refused. The
// error must carry ssh's own reason and the join that fixes it, not just "exit
// status 255" -- Output() alone drops the reason from stderr.
func TestRefusedKeyAtMountBackNamesJoin(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "ssh")
	script := "#!/bin/sh\necho 'mesh@beta: Permission denied (publickey,password).' >&2\nexit 255\n"
	if err := os.WriteFile(stub, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(stub, 0o755); err != nil { //nolint:gosec // a test stub must be executable
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"},
		{Name: "beta", Host: "beta", Kind: netfile.SSH},
	}}
	var errb bytes.Buffer
	s := &session{net: n, opts: Options{Err: &errb, Log: &errb}}
	err := s.mountBack()
	if err == nil {
		t.Fatal("mountBack succeeded while beta refused the key")
	}
	for _, want := range []string{"Permission denied", "run bssh join beta"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}
