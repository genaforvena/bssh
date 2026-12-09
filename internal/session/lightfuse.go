// The FUSE server for light members: the kernel's view of /<name> on this
// machine, backed by a light member's tree read over ssh or adb. It is
// read-only by construction: every modifying operation is refused with EROFS,
// and the mount itself is read-only.

package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

// fuseServer owns one FUSE mount of a light member.
type fuseServer struct {
	fs     *lightFS
	server *fuse.Server
}

// mount starts the server at point with the given mount options.
func (f *fuseServer) mount(point string, options []string) error {
	opts := &fs.Options{MountOptions: fuse.MountOptions{
		Options:       options,
		FsName:        "bssh",
		DisableXAttrs: true,
		// MaxWrite is also the mount's max_read: one READ is one command
		// on the member, so it should be as large as the kernel allows.
		MaxReadAhead: readLimit,
		MaxWrite:     readLimit,
	}}
	root := &lightNode{fs: f.fs, path: "/"}
	server, err := fs.Mount(point, root, opts)
	if err != nil {
		return err
	}
	f.server = server
	return nil
}

// unmount unmounts the mount and waits for the serve loop to end. go-fuse's
// Unmount already waits when it succeeds. It returns early when the point is
// already unmounted (the session's own teardown did it) without ending the
// loop, so waiting unconditionally would hang forever and keep the holder's
// socket (row 10.2: the next session dials a socket nobody serves). After a
// failed unmount the loop gets a short grace, then the holder returns and
// the process exit releases the fd.
func (f *fuseServer) unmount() {
	if f.server == nil {
		return
	}
	if err := f.server.Unmount(); err == nil {
		f.server.Wait()
		return
	}
	done := make(chan struct{})
	go func() {
		f.server.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

// lightNode is one path on the member. Its inode number is the path's hash, so
// the kernel's cache is stable across lookups.
type lightNode struct {
	fs.Inode
	fs   *lightFS
	path string // absolute on the member; "/" is the root
}

var (
	_ fs.NodeGetattrer  = (*lightNode)(nil)
	_ fs.NodeLookuper   = (*lightNode)(nil)
	_ fs.NodeReaddirer  = (*lightNode)(nil)
	_ fs.NodeOpener     = (*lightNode)(nil)
	_ fs.NodeReader     = (*lightNode)(nil)
	_ fs.NodeReadlinker = (*lightNode)(nil)
	_ fs.NodeStatfser   = (*lightNode)(nil)
	_ fs.NodeAccesser   = (*lightNode)(nil)
	_ fs.NodeSetattrer  = (*lightNode)(nil)
	_ fs.NodeCreater    = (*lightNode)(nil)
	_ fs.NodeMkdirer    = (*lightNode)(nil)
	_ fs.NodeMknoder    = (*lightNode)(nil)
	_ fs.NodeUnlinker   = (*lightNode)(nil)
	_ fs.NodeRmdirer    = (*lightNode)(nil)
	_ fs.NodeRenamer    = (*lightNode)(nil)
	_ fs.NodeSymlinker  = (*lightNode)(nil)
	_ fs.NodeLinker     = (*lightNode)(nil)
)

// join returns a child path, keeping "/" as "/".
func joinPath(dir, name string) string {
	if dir == "/" {
		return "/" + name
	}
	return dir + "/" + name
}

func (n *lightNode) fill(a attr, out *fuse.Attr) {
	out.Mode = a.mode
	out.Size = a.size
	mtime := uint64(a.mtime) //nolint:gosec // a kernel timespec is non-negative seconds
	out.Atime = mtime
	out.Mtime = mtime
	out.Ctime = mtime
	out.Ino = inode(n.path)
	out.Nlink = 1
	if a.mode&syscall.S_IFMT == syscall.S_IFDIR {
		out.Nlink = 2
	}
}

func (n *lightNode) Getattr(_ context.Context, _ fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	a, err := n.fs.stat(n.path)
	if err != nil {
		return n.fuseErrno(err)
	}
	n.fill(a, &out.Attr)
	out.SetTimeout(1 * time.Second)
	return 0
}

func (n *lightNode) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	p := joinPath(n.path, name)
	a, err := n.fs.stat(p)
	if err != nil {
		return nil, n.fuseErrno(err)
	}
	child := &lightNode{fs: n.fs, path: p}
	n.fill(a, &out.Attr)
	out.SetEntryTimeout(1 * time.Second)
	out.SetAttrTimeout(1 * time.Second)
	return n.NewInode(ctx, child, fs.StableAttr{Mode: a.mode, Ino: inode(p)}), 0
}

func (n *lightNode) Readdir(_ context.Context) (fs.DirStream, syscall.Errno) {
	names, err := n.fs.readdir(n.path)
	if err != nil {
		return nil, n.fuseErrno(err)
	}
	entries := make([]fuse.DirEntry, 0, len(names))
	for _, name := range names {
		a, err := n.fs.stat(joinPath(n.path, name))
		if err != nil {
			// A name that vanished between listing and stat: a link
			// is the safe default, the next lookup says more. A
			// member that stalled is named in the error and the
			// listing fails, rather than spending stallLimit per
			// name on a member that never answers.
			var stall *stallError
			if errors.As(err, &stall) {
				return nil, n.fuseErrno(err)
			}
			entries = append(entries, fuse.DirEntry{Name: name, Mode: fuse.S_IFLNK})
			continue
		}
		entries = append(entries, fuse.DirEntry{Name: name, Mode: a.mode & syscall.S_IFMT, Ino: inode(joinPath(n.path, name))})
	}
	return fs.NewListDirStream(entries), 0
}

func (n *lightNode) Open(_ context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	// No handle state: every read opens its own short-lived command on the
	// member, so nothing is held there between reads.
	if flags&uint32(os.O_WRONLY|os.O_RDWR|os.O_CREATE|os.O_TRUNC|os.O_APPEND) != 0 {
		return nil, 0, syscall.EROFS
	}
	return nil, fuse.FOPEN_KEEP_CACHE, 0
}

func (n *lightNode) Read(_ context.Context, _ fs.FileHandle, dest []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	data, err := n.fs.read(n.path, off, len(dest))
	if err != nil {
		return nil, n.fuseErrno(err)
	}
	return fuse.ReadResultData(data), 0
}

func (n *lightNode) Readlink(_ context.Context) ([]byte, syscall.Errno) {
	target, err := n.fs.readlink(n.path)
	if err != nil {
		return nil, n.fuseErrno(err)
	}
	return []byte(target), 0
}

func (n *lightNode) Statfs(_ context.Context, out *fuse.StatfsOut) syscall.Errno {
	out.Bsize = 4096
	out.Frsize = 4096
	out.NameLen = 255
	return 0
}

func (n *lightNode) Access(_ context.Context, mask uint32) syscall.Errno {
	if mask&2 != 0 { // W_OK
		return syscall.EROFS
	}
	return 0
}

// Every modifying operation is refused: a light member is read-only, and the
// design says there is no setting that allows it.

func (n *lightNode) Setattr(_ context.Context, _ fs.FileHandle, _ *fuse.SetAttrIn, _ *fuse.AttrOut) syscall.Errno {
	return syscall.EROFS
}

func (n *lightNode) Create(_ context.Context, _ string, _ uint32, _ uint32, _ *fuse.EntryOut) (*fs.Inode, fs.FileHandle, uint32, syscall.Errno) {
	return nil, nil, 0, syscall.EROFS
}

func (n *lightNode) Mkdir(_ context.Context, _ string, _ uint32, _ *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	return nil, syscall.EROFS
}

func (n *lightNode) Mknod(_ context.Context, _ string, _ uint32, _ uint32, _ *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	return nil, syscall.EROFS
}

func (n *lightNode) Unlink(_ context.Context, _ string) syscall.Errno { return syscall.EROFS }

func (n *lightNode) Rmdir(_ context.Context, _ string) syscall.Errno { return syscall.EROFS }

func (n *lightNode) Rename(_ context.Context, _ string, _ fs.InodeEmbedder, _ string, _ uint32) syscall.Errno {
	return syscall.EROFS
}

func (n *lightNode) Symlink(_ context.Context, _, _ string, _ *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	return nil, syscall.EROFS
}

func (n *lightNode) Link(_ context.Context, _ fs.InodeEmbedder, _ string, _ *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	return nil, syscall.EROFS
}

// errno maps a member error to the kernel's error: a missing path is ENOENT,
// anything else is a member failure the shell reports as an I/O error.
func errno(err error) syscall.Errno {
	if err == nil {
		return 0
	}
	if os.IsNotExist(err) {
		return syscall.ENOENT
	}
	if os.IsPermission(err) {
		return syscall.EACCES
	}
	return syscall.EIO
}

// fuseErrno names a member failure before turning it into the kernel's error.
// The kernel only shows the errno ("I/O error"), so the reason -- which member,
// and that it stalled -- would otherwise be lost; it goes to the holder's log,
// the one place a FUSE error can be reported (row 10.5). The kernel retries a
// failing call, so each path is written once, not once per retry.
func (n *lightNode) fuseErrno(err error) syscall.Errno {
	if errno(err) == syscall.EIO {
		if _, seen := n.fs.reported.LoadOrStore(n.path, true); !seen {
			fmt.Fprintf(os.Stderr, "bssh: %s: %s: %v\n", n.fs.name, n.path, err)
		}
	}
	return errno(err)
}

// inode is the kernel inode number for a member path: a stable hash of it.
func inode(p string) uint64 {
	const offset64 = 14695981039346656037
	const prime64 = 1099511628211
	h := uint64(offset64)
	for i := range len(p) {
		h ^= uint64(p[i])
		h *= prime64
	}
	if h == 0 || h == 1 {
		h += 2
	}
	return h
}

// newFuseServer builds the FUSE server for one light member.
func newFuseServer(l *lightFS) *fuseServer {
	return &fuseServer{fs: l}
}
