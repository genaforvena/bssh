// The reverse view for members that mount with sshfs: this machine serves its tree over SFTP
// on the SSH channel bssh already has, so nothing extra is needed on the member. The view
// leaves out the session's own /<machine> mounts: a member seeing them would see itself
// through us, /alpha/beta/alpha/..., and no recursive walk would ever end (row 4.4).

package session

import (
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/pkg/sftp"
)

// hideList are absolute paths that the reverse view does not show, with everything under them.
type hideList []string

// hidden reports whether p is a hidden path or lies under one.
func (h hideList) hidden(p string) bool {
	clean := path.Clean("/" + p)
	for _, name := range h {
		if clean == name || strings.HasPrefix(clean, name+"/") {
			return true
		}
	}
	return false
}

// serveSFTP serves this machine's filesystem over an SFTP stream until it ends.
func serveSFTP(rwc io.ReadWriteCloser, hide hideList) error {
	h := osHandler{hide: hide}
	server := sftp.NewRequestServer(rwc, sftp.Handlers{
		FileGet:  h,
		FilePut:  h,
		FileCmd:  h,
		FileList: h,
	})
	return server.Serve()
}

// osHandler is the SFTP request handler set backed by the local filesystem, minus hide.
type osHandler struct {
	hide hideList
}

// check returns the path to use, or ErrNotExist for a hidden one.
//
// The kernel resolves symbolic links only after this check, so a link whose
// own name is visible could still reach a hidden tree (/tmp/x -> /proc). The
// path is therefore resolved first and the result checked as well.
//
// A leaf that does not exist yet (create, rename target) is checked by where
// its parent really is -- and by where a dangling link at the leaf points:
// creating through it would land at the link's target, so the target is
// resolved too, as many times as the link chain needs.
func (h osHandler) check(p string) (string, error) {
	clean := path.Clean("/" + p)
	if h.hide.hidden(clean) {
		return "", os.ErrNotExist
	}
	// A link at the leaf whose target does not exist yet is followed by hand:
	// creating through it creates the target, and EvalSymlinks alone stops at
	// the first missing element.
	leaf := clean
	for i := 0; i < 40; i++ { // bounded, as EvalSymlinks bounds a chain
		target, err := os.Readlink(leaf)
		if err != nil {
			break // not a link: the parent check below is the remaining question
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(leaf), target)
		}
		leaf = filepath.Clean(target)
		if h.hide.hidden(leaf) {
			return "", os.ErrNotExist
		}
	}
	if resolved, err := filepath.EvalSymlinks(leaf); err == nil {
		if h.hide.hidden(resolved) {
			return "", os.ErrNotExist
		}
	} else if resolved, err := filepath.EvalSymlinks(filepath.Dir(leaf)); err == nil {
		// The leaf does not exist yet (create, rename target): check where
		// its parent really is.
		if h.hide.hidden(filepath.Join(resolved, filepath.Base(leaf))) {
			return "", os.ErrNotExist
		}
	}
	return clean, nil
}

func openFlags(f sftp.FileOpenFlags) int {
	flag := os.O_RDONLY
	switch {
	case f.Read && f.Write:
		flag = os.O_RDWR
	case f.Write:
		flag = os.O_WRONLY
	}
	if f.Creat {
		flag |= os.O_CREATE
	}
	if f.Trunc {
		flag |= os.O_TRUNC
	}
	if f.Excl {
		flag |= os.O_EXCL
	}
	// Append is not used: the client sends the offset of every write, and
	// O_APPEND would override it.
	return flag
}

func (h osHandler) open(r *sftp.Request) (*os.File, error) {
	name, err := h.check(r.Filepath)
	if err != nil {
		return nil, err
	}
	mode := os.FileMode(0o644)
	if r.AttrFlags().Permissions {
		mode = r.Attributes().FileMode() & os.ModePerm
	}
	return os.OpenFile(name, openFlags(r.Pflags()), mode)
}

// Fileread opens a file for reading (Method Get).
func (h osHandler) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	f, err := h.open(r)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Filewrite opens a file for writing (Method Put).
func (h osHandler) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	f, err := h.open(r)
	if err != nil {
		return nil, err
	}
	return f, nil
}

// Filecmd makes a metadata or namespace change.
func (h osHandler) Filecmd(r *sftp.Request) error {
	if r.Method == "Setstat" {
		return h.setstat(r)
	}
	name, err := h.check(r.Filepath)
	if err != nil {
		return err
	}
	switch r.Method {
	case "Rename", "PosixRename":
		target, err := h.check(r.Target)
		if err != nil {
			return err
		}
		return os.Rename(name, target)
	case "Rmdir", "Remove":
		return os.Remove(name)
	case "Mkdir":
		// The mode the system sftp-server uses; the umask still applies.
		return os.Mkdir(name, 0o755) //nolint:gosec // a directory the member asked for, as sftp-server makes it
	case "Link":
		target, err := h.check(r.Target)
		if err != nil {
			return err
		}
		return os.Link(name, target)
	case "Symlink":
		// r.Filepath is the link's target, r.Target the link's path.
		link, err := h.check(r.Target)
		if err != nil {
			return err
		}
		return os.Symlink(r.Filepath, link)
	}
	return os.ErrInvalid
}

// setstat applies the attributes of a Setstat request, each only when the
// request carried it.
func (h osHandler) setstat(r *sftp.Request) error {
	name, err := h.check(r.Filepath)
	if err != nil {
		return err
	}
	flags := r.AttrFlags()
	attrs := r.Attributes()
	if flags.Size {
		if attrs.Size > math.MaxInt64 {
			return os.ErrInvalid
		}
		if err := os.Truncate(name, int64(attrs.Size)); err != nil {
			return err
		}
	}
	if flags.Permissions {
		if err := os.Chmod(name, attrs.FileMode()&os.ModePerm); err != nil {
			return err
		}
	}
	if flags.Acmodtime {
		if err := os.Chtimes(name, attrs.AccessTime(), attrs.ModTime()); err != nil {
			return err
		}
	}
	if flags.UidGid {
		if err := os.Chown(name, int(attrs.UID), int(attrs.GID)); err != nil {
			return err
		}
	}
	return nil
}

// Filelist lists a directory or stats a path.
func (h osHandler) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	name, err := h.check(r.Filepath)
	if err != nil {
		return nil, err
	}
	switch r.Method {
	case "List":
		entries, err := os.ReadDir(name)
		if err != nil {
			return nil, err
		}
		list := make(listerat, 0, len(entries))
		for _, e := range entries {
			if h.hide.hidden(path.Join(name, e.Name())) {
				continue
			}
			info, err := e.Info()
			if err != nil {
				return nil, err
			}
			list = append(list, info)
		}
		return list, nil
	case "Stat":
		info, err := os.Stat(name)
		if err != nil {
			return nil, err
		}
		return listerat{info}, nil
	case "Lstat":
		info, err := os.Lstat(name)
		if err != nil {
			return nil, err
		}
		return listerat{info}, nil
	}
	return nil, os.ErrInvalid
}

// Lstat asks Filelist for a stat that does not follow a symbolic link.
func (h osHandler) Lstat(r *sftp.Request) (sftp.ListerAt, error) {
	r.Method = "Lstat"
	return h.Filelist(r)
}

// Readlink returns a symbolic link's target.
func (h osHandler) Readlink(p string) (string, error) {
	name, err := h.check(p)
	if err != nil {
		return "", err
	}
	return os.Readlink(name)
}

// RealPath returns the cleaned absolute path; it does not resolve links, as the
// SFTP realpath request only needs a stable name.
func (h osHandler) RealPath(p string) (string, error) {
	return path.Clean("/" + p), nil
}

// listerat is a fixed list of directory entries served in chunks.
type listerat []os.FileInfo

// ListAt fills f from the list at offset, modelled on io.ReaderAt.
func (l listerat) ListAt(f []os.FileInfo, offset int64) (int, error) {
	if offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(f, l[offset:])
	if n < len(f) {
		return n, io.EOF
	}
	return n, nil
}
