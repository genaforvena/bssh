// The reverse view for members without sshfs (macOS): this machine serves its tree over NFSv3 on
// loopback, ssh forwards the port to the member, and the member mounts it with its own mount_nfs.
// Nothing is installed there. NFS carries no password, so the server grants one mount only: the
// member's. File handles are random, so a later connection has nothing to name a file with.

package session

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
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
// when its input ends, which is when bssh closes the session or dies.
func nfsMountScript(point string, port int) string {
	p := shellQuote(point)
	opts := fmt.Sprintf("vers=3,tcp,port=%d,mountport=%d,nolocks,soft,intr,timeo=50,retrans=3", port, port)
	return "mount_nfs -o " + opts + " 127.0.0.1:/ " + p + " || exit 1\n" +
		"trap 'sync; umount -f " + point + "; echo " + unmountedLine + "' EXIT\n" +
		"trap 'exit 0' HUP INT TERM PIPE\n" +
		"echo " + mountedLine + "\n" +
		"cat >/dev/null\n"
}

// lastLine is the last non-empty line of s, trimmed: a command's own last
// words about why it failed, or "" when it said nothing.
func lastLine(s string) string {
	last := ""
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			last = line
		}
	}
	return last
}

// mountBackFailed is startNFS's failure as one line for a person and for the
// usage log: what was being mounted, why it did not appear, and the member's
// own last words on stderr when it said any. A bare "EOF" from the ended ssh
// is replaced by what it means, since the member's error was printed to the
// stderr and is not kept in the log.
func mountBackFailed(host, point string, cause error, memberOut string) error {
	if said := lastLine(memberOut); said != "" {
		cause = fmt.Errorf("%w: %s", cause, said)
	} else if cause.Error() == "EOF" {
		cause = errors.New("the connection to it ended before the mount appeared (its error is above; bssh show " + strings.TrimPrefix(point, "/") + " says whether it is reachable and joined)")
	}
	return fmt.Errorf("%s: mounting this machine at %s failed: %w", host, point, cause)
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

// freeRemotePort asks host's shell for a loopback port it can bind right now, so the reverse
// forward does not collide with a port already in use there. The shell closes the socket at
// once; the sshd then binds it for the forward. A shell without a way to bind falls back to a
// random port in the 40000..59999 range, and a collision then shows as a forward error.
func freeRemotePort(host string) int {
	// #nosec G204 -- host is the network file's SSH destination.
	out, err := exec.Command("ssh", "-o", "ControlPath=none", "-o", "BatchMode=yes", host,
		"python3 -c 'import socket; s=socket.socket(); s.bind((\"127.0.0.1\", 0)); print(s.getsockname()[1]); s.close()' 2>/dev/null || "+
			"perl -e 'use Socket; socket(S, PF_INET, SOCK_STREAM, 0) or die; bind(S, sockaddr_in(0, inet_aton(\"127.0.0.1\"))) or die; "+
			"print (sockport(S)); close S'").Output()
	if err == nil {
		if port, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && port > 0 {
			return port
		}
	}
	n, err := rand.Int(rand.Reader, big.NewInt(20000))
	if err != nil {
		return 40000
	}
	return 40000 + int(n.Int64())
}

// startNFS gives host this machine at point over NFS: a server on loopback, an
// ssh forward to host, and mount_nfs there. It runs in the mount holder, so
// every session of the network shares the one mount: macOS's NFS server grants
// one mount only, and a second mount_nfs is refused (acceptance row 9.2). It
// returns the wait for the mount to end after it is unmounted.
func startNFS(host, point string, hide []string) (func(), error) {
	listener, err := serveNFS("/", hide)
	if err != nil {
		return nil, err
	}
	local, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		_ = listener.Close()
		return nil, fmt.Errorf("nfs server: no TCP port")
	}
	remotePort := freeRemotePort(host)
	ctx, cancel := context.WithCancel(context.Background())
	// #nosec G204 -- host is the network file's SSH destination; point is a validated member name.
	cmd := exec.CommandContext(ctx, "ssh", "-o", "ControlPath=none", "-o", "ExitOnForwardFailure=yes",
		"-R", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", remotePort, local.Port),
		host, nfsMountScript(point, remotePort))
	// The member's own words (mount_nfs's error, ssh's refusal) go to this
	// process's stderr, which a run's output shows but the usage log does not
	// keep: one line here names the failure for the log too, instead of a bare
	// "EOF" from the ended ssh (the owner's runs showed 12x that).
	var memberOut strings.Builder
	cmd.Stderr = io.MultiWriter(os.Stderr, &memberOut)
	cmd.SysProcAttr = childAttr()
	fail := func(cause error) (func(), error) {
		cancel()
		_ = listener.Close()
		return nil, mountBackFailed(host, point, cause, memberOut.String())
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
			fmt.Fprintf(os.Stderr, "bssh: %s: %s may still be mounted\n", host, point)
		}
		// ssh would now wait for the forwarded connection the member keeps open.
		cancel()
		_ = cmd.Wait()
		_ = listener.Close()
	}, nil
}

// isDarwin reports whether host runs macOS. A refused key is worded by
// loginHint: ssh's own reason is on stderr, which Output() drops, so the caller
// would otherwise say only "exit status 255" and never name the join (row 9.3).
func isDarwin(host, member string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), mountWait)
	defer cancel()
	// #nosec G204 -- host is the network file's SSH destination.
	cmd := exec.CommandContext(ctx, "ssh", "-o", "ConnectTimeout=10", "-o", "BatchMode=yes", host, "uname", "-s")
	var errOut strings.Builder
	cmd.Stderr = &errOut
	out, err := cmd.Output()
	if err != nil {
		if why := strings.TrimSpace(errOut.String()); why != "" {
			err = fmt.Errorf("%w: %s", err, why)
		}
		return false, loginHint(fmt.Errorf("%s: cannot reach it over ssh: %w", member, err), member)
	}
	return strings.TrimSpace(string(out)) == "Darwin", nil
}
