// The reverse view for members without sshfs (macOS): this machine serves its tree over NFSv3 on
// loopback, ssh forwards the port to the member, and the member mounts it with its own mount_nfs.
// Nothing is installed there. NFS carries no password, so the server grants one mount only: the
// member's. File handles are random, so a later connection has nothing to name a file with.

package session

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	billy "github.com/go-git/go-billy/v5"
	"github.com/go-git/go-billy/v5/osfs"
	nfs "github.com/willscott/go-nfs"
	nfshelper "github.com/willscott/go-nfs/helpers"
)

const (
	mountedLine   = "bssh-mounted"
	unmountedLine = "bssh-unmounted"
)

// view is this machine's tree without the session's own /<machine> entries, so a walk on the member
// does not come back to itself. Writes and metadata changes go to the real files.
type view struct {
	billy.Filesystem
	root string   // the served tree, resolved
	hide []string // names directly under root
}

func (v view) real(name string) string { return path.Join(v.root, path.Join("/", name)) }

func (v view) hidden(name string) bool {
	first, _, _ := strings.Cut(strings.TrimPrefix(path.Join("/", name), "/"), "/")
	for _, h := range v.hide {
		if first == h {
			return true
		}
	}
	return false
}

func (v view) Open(name string) (billy.File, error) { return v.OpenFile(name, os.O_RDONLY, 0) }

func (v view) Create(name string) (billy.File, error) {
	return v.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o666)
}

func (v view) OpenFile(name string, flag int, perm os.FileMode) (billy.File, error) {
	if v.hidden(name) {
		return nil, os.ErrNotExist
	}
	return v.Filesystem.OpenFile(name, flag, perm)
}

func (v view) Stat(name string) (os.FileInfo, error) {
	if v.hidden(name) {
		return nil, os.ErrNotExist
	}
	return v.Filesystem.Stat(name)
}

func (v view) Lstat(name string) (os.FileInfo, error) {
	if v.hidden(name) {
		return nil, os.ErrNotExist
	}
	return v.Filesystem.Lstat(name)
}

func (v view) ReadDir(name string) ([]os.FileInfo, error) {
	if v.hidden(name) {
		return nil, os.ErrNotExist
	}
	all, err := v.Filesystem.ReadDir(name)
	if err != nil {
		return nil, err
	}
	kept := all[:0]
	for _, info := range all {
		if !v.hidden(path.Join(name, info.Name())) {
			kept = append(kept, info)
		}
	}
	return kept, nil
}

func (v view) Remove(name string) error {
	if v.hidden(name) {
		return os.ErrNotExist
	}
	return v.Filesystem.Remove(name)
}

func (v view) Rename(from, to string) error {
	if v.hidden(from) || v.hidden(to) {
		return os.ErrNotExist
	}
	return v.Filesystem.Rename(from, to)
}

func (v view) Chmod(name string, mode os.FileMode) error {
	if err := v.check(name); err != nil {
		return err
	}
	return v.Filesystem.(billy.Chmod).Chmod(name, mode)
}

func (v view) Chtimes(name string, atime, mtime time.Time) error {
	if err := v.check(name); err != nil {
		return err
	}
	return os.Chtimes(v.real(name), atime, mtime)
}

// Chown and Lchown succeed without doing anything: user ids differ between machines.
func (v view) Chown(string, int, int) error  { return nil }
func (v view) Lchown(string, int, int) error { return nil }

// check refuses a name that is hidden or whose resolved path leaves the served tree.
func (v view) check(name string) error {
	if v.hidden(name) {
		return os.ErrNotExist
	}
	resolved, err := filepath.EvalSymlinks(v.real(name))
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(v.root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return os.ErrNotExist
	}
	return nil
}

func newView(root string, hide []string) view {
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	return view{Filesystem: osfs.New(root, osfs.WithBoundOS()), root: root, hide: hide}
}

// nfsMountScript runs on the member for as long as the session: it mounts, says so, and unmounts
// when its input ends, which is when bssh closes the session or dies. sshd reports the port it
// allocated for the forward on stderr as "Allocated port N"; the script reads it from there.
func nfsMountScript(point string) string {
	p := shellQuote(point)
	return "read -r _ _ port <&2 || exit 1\n" +
		"mount_nfs -o vers=3,tcp,port=$port,mountport=$port,nolocks,soft,intr,timeo=50,retrans=3 127.0.0.1:/ " + p + " || exit 1\n" +
		"trap 'sync; umount -f " + point + "; echo " + unmountedLine + "' EXIT\n" +
		"trap 'exit 0' HUP INT TERM PIPE\n" +
		"echo " + mountedLine + "\n" +
		"cat >/dev/null\n"
}

// onceMount grants the first mount request and refuses every later one.
type onceMount struct {
	nfs.Handler
	taken atomic.Bool
}

func (o *onceMount) Mount(ctx context.Context, conn net.Conn, req nfs.MountRequest) (nfs.MountStatus, billy.Filesystem, []nfs.AuthFlavor) {
	status, tree, flavors := o.Handler.Mount(ctx, conn, req)
	if status == nfs.MountStatusOk && !o.taken.CompareAndSwap(false, true) {
		// go-nfs builds a handle from the tree even when refusing (a nil tree panics) and
		// sends it only on MountStatusOk.
		return nfs.MountStatusErrAcces, tree, nil
	}
	return status, tree, flavors
}

// serveNFS serves root without the hidden names on a loopback port until the listener is closed.
func serveNFS(root string, hide []string) (net.Listener, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("nfs server: %w", err)
	}
	once := &onceMount{Handler: nfshelper.NewNullAuthHandler(newView(root, hide))}
	handler := nfshelper.NewCachingHandler(once, 1<<16)
	go func() { _ = nfs.Serve(listener, handler) }()
	return listener, nil
}

// mountBackNFS gives host this machine at point over NFS. stop unmounts and ends the server.
func (s *session) mountBackNFS(host, point string, hide []string) (stop func(), err error) {
	listener, err := serveNFS("/", hide)
	if err != nil {
		return nil, err
	}
	local, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		return nil, fmt.Errorf("nfs server: no TCP port")
	}
	ctx, cancel := context.WithCancel(context.Background())
	// Port 0: let the member's sshd pick a free port instead of guessing one
	// that may already be in use there.
	// #nosec G204 -- host is the network file's SSH destination; point is a validated member name.
	cmd := exec.CommandContext(ctx, "ssh", "-o", "ControlPath=none", "-o", "ExitOnForwardFailure=yes",
		"-R", fmt.Sprintf("127.0.0.1:0:127.0.0.1:%d", local.Port),
		host, nfsMountScript(point))
	cmd.Stderr = s.opts.Err
	cmd.SysProcAttr = childAttr()
	fail := func(cause error) (func(), error) {
		cancel()
		_ = listener.Close()
		return nil, fmt.Errorf("%s: mounting this machine at %s: %w", host, point, cause)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fail(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fail(err)
	}
	if err := cmd.Start(); err != nil {
		return fail(err)
	}
	ready := make(chan error, 1)
	unmounted := make(chan struct{})
	go func() {
		defer close(unmounted)
		lines := bufio.NewReader(stdout)
		line, err := lines.ReadString('\n')
		if err == nil && strings.TrimSpace(line) != mountedLine {
			err = fmt.Errorf("unexpected output %q", line)
		}
		ready <- err
		for err == nil {
			line, err = lines.ReadString('\n')
			if strings.TrimSpace(line) == unmountedLine {
				return
			}
		}
	}()
	select {
	case err := <-ready:
		if err != nil {
			return fail(err)
		}
	case <-time.After(mountWait):
		return fail(fmt.Errorf("not mounted within %s", mountWait))
	}
	return func() {
		_ = stdin.Close() // the script unmounts while the forward still works
		select {
		case <-unmounted:
		case <-time.After(mountWait):
			fmt.Fprintf(s.opts.Err, "bssh: %s: %s may still be mounted\n", host, point)
		}
		// ssh would now wait for the forwarded connection the member keeps open.
		cancel()
		_ = cmd.Wait()
		_ = listener.Close()
	}, nil
}

// isDarwin reports whether host runs macOS.
func isDarwin(host string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mountWait)
	defer cancel()
	// #nosec G204 -- host is the network file's SSH destination.
	out, err := exec.CommandContext(ctx, "ssh", "-o", "ConnectTimeout=10", "-o", "BatchMode=yes", host, "uname", "-s").Output()
	if err != nil {
		return false, fmt.Errorf("%s: cannot reach it over ssh: %w", host, err)
	}
	return strings.TrimSpace(string(out)) == "Darwin", nil
}
