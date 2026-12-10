// Light members: machines that are never joined and need nothing installed on
// them (a router, a phone). Their tree is read over plain ssh shell commands
// (or adb) and served to the shell at /<name> by a userspace read-only FUSE
// filesystem, so ls, cat, find and copies out work unchanged, writing is
// refused by the kernel as read-only, and a program under /<name> runs there.

package session

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/genaforvena/bssh/internal/netfile"
)

// readLimit bounds one read from a light member: the mount's max_read (and
// max write) and the cap on one command's output.
const readLimit = 1 << 20

// lightFS is a light member's read-only filesystem as the FUSE server sees it:
// paths are absolute on the member, and every call goes to the member itself.
type lightFS struct {
	name string
	// run runs one command on the member and returns its stdout and status.
	run func(ctx context.Context, argv []string, stdin []byte) ([]byte, int, error)
	// stalling is set once a command on the member was cut at stallLimit:
	// every later call fails at once with the same error, so a client
	// walking a tree does not spend 30 s per name on a member that never
	// answers. Reset when a command answers again.
	stalling atomic.Bool
	// reported holds the paths already written to the log, so a kernel that
	// retries a failing call does not flood it with the same line.
	reported sync.Map
	// listed caches a directory's listing for the session: one round trip
	// per directory, however often a client lists it (row 10.9).
	listedMu sync.Mutex
	listed   map[string][]dirEntry
}

// stallLimit is how long one command on a light member may go without
// answering. A member that is slow but working sends output and keeps
// going; one that never answers (a forced command that sleeps, a wedged
// shell) is cut here, so a listing or read gives up within 30 s instead of
// hanging the session (row 10.5). A member that stalls between many reads
// of one big file gets the same limit for each read, not for the whole file.
const stallLimit = 30 * time.Second

// stallError is a command on a member that did not answer within stallLimit.
type stallError struct {
	member string
}

func (e *stallError) Error() string { return e.member + ": no answer within " + stallLimit.String() }

// exec runs one command on the member, remembering a stall: once one command
// is cut at stallLimit, every later call fails at once with the same error,
// until a command answers again. Without it a client walking a tree pays 30 s
// per name on a member that never answers (row 10.5).
func (l *lightFS) exec(ctx context.Context, argv []string) ([]byte, int, error) {
	if l.stalling.Load() {
		return nil, -1, &stallError{member: l.name}
	}
	out, status, err := l.run(ctx, argv, nil)
	var stall *stallError
	switch {
	case errors.As(err, &stall):
		l.stalling.Store(true)
	case err == nil && status == 0:
		l.stalling.Store(false)
	}
	return out, status, err
}

// ctx is the context of one call on the member, bounded by stallLimit:
// exec.CommandContext kills the ssh (or adb) command when it expires, and
// the runner reports that as a stallError naming the member.
func (l *lightFS) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), stallLimit)
}

// attr is what a member said about a path, in the kernel's own mode bits
// (syscall.S_IFDIR and friends, not Go's os.FileMode).
type attr struct {
	mode  uint32
	size  uint64
	mtime int64 // seconds since the epoch
}

// stat reads one path's metadata from the member: a directory, a regular file,
// a link as itself, or another node as a plain read-only file.
func (l *lightFS) stat(p string) (attr, error) {
	q := shellQuote(p)
	ctx, cancel := l.ctx()
	defer cancel()
	out, status, err := l.exec(ctx, []string{
		// The type tests are stat(2) on the member, which never opens
		// the name; wc -c does open it, so it runs only for a regular
		// file. Reading the size of a fifo would block until a writer
		// came, the whole stallLimit (row 10.9).
		"if [ -L " + q + " ]; then echo link; " +
			"elif [ -d " + q + " ]; then echo dir; " +
			"elif [ -f " + q + " ]; then echo file; " +
			"elif [ -e " + q + " ]; then echo other; " +
			"else exit 3; fi; " +
			"if [ -f " + q + " ]; then wc -c < " + q + " 2>/dev/null || echo 0; else echo 0; fi; " +
			"if [ -x " + q + " ]; then echo x; else echo -; fi; " +
			"stat -c %Y " + q + " 2>/dev/null || echo 0",
	})
	if err != nil {
		return attr{}, err
	}
	if status == 3 {
		return attr{}, os.ErrNotExist
	}
	lines := strings.Fields(string(out))
	if status != 0 || len(lines) < 1 {
		return attr{}, fmt.Errorf("%s: %s", p, strings.TrimSpace(string(out)))
	}
	a := attr{mode: dirMode('f', len(lines) > 2 && lines[2] == "x")}
	switch lines[0] {
	case "dir":
		a.mode = syscall.S_IFDIR | 0o555
	case "link":
		a.mode = syscall.S_IFLNK | 0o777
	}
	if len(lines) > 1 {
		a.size, _ = strconv.ParseUint(lines[1], 10, 64)
	}
	if len(lines) > 3 {
		a.mtime, _ = strconv.ParseInt(lines[3], 10, 64)
	}
	return a, nil
}

// read returns up to size bytes at off from a regular file.
func (l *lightFS) read(p string, off int64, size int) ([]byte, error) {
	if size <= 0 {
		return nil, nil
	}
	if size > readLimit {
		size = readLimit
	}
	ctx, cancel := l.ctx()
	defer cancel()
	out, status, err := l.exec(ctx, readArgv(p, off, size))
	if err != nil {
		return nil, err
	}
	if status != 0 {
		return nil, fmt.Errorf("%s: reading: status %d", p, status)
	}
	return out, nil
}

// readArgv is the command that prints size bytes at off. dd seeks by blocks,
// so the read starts at a block boundary and the rest is dropped: bs=1 with
// skip=off would read off bytes one at a time on the member.
func readArgv(p string, off int64, size int) []string {
	const block = 64 << 10
	start := off - off%block
	span := int(off-start) + size
	count := (span + block - 1) / block
	return []string{
		"dd if=" + shellQuote(p) + " bs=" + strconv.Itoa(block) +
			" skip=" + strconv.FormatInt(start/block, 10) +
			" count=" + strconv.Itoa(count) + " iflag=fullblock 2>/dev/null | tail -c +" +
			strconv.Itoa(int(off-start)+1) + " | head -c " + strconv.Itoa(size),
	}
}

// readdir lists one directory in one round trip: a single command prints
// every name with its kind, size and time, so a listing of N entries is one
// ssh command, not N+1, and the result is kept for the session, so listing
// the same directory again costs nothing (row 10.9).
func (l *lightFS) readdir(p string) ([]dirEntry, error) {
	l.listedMu.Lock()
	if e, ok := l.listed[p]; ok {
		l.listedMu.Unlock()
		return e, nil
	}
	l.listedMu.Unlock()
	q := shellQuote(p)
	// -L before -d: a link to a directory is still a link, as stat of a
	// name says. The three globs are every name, dotfiles included; a glob
	// with no match is skipped by the existence test. The type tests, the
	// mode and the time are stat(2) on the member, inside this one command,
	// so a file's size and time come with the listing and a lookup after it
	// needs nothing. The size is read only for a regular file: wc -c opens
	// the name, and opening a fifo blocks until a writer comes, for the
	// whole stallLimit, and then poisons the member (row 10.9).
	cmd := "cd " + q + " || exit 1; for n in * .[!.]* ..?*; do " +
		"if [ -L \"$n\" ]; then t=l; elif [ -d \"$n\" ]; then t=d; elif [ -f \"$n\" ]; then t=f; " +
		"elif [ -e \"$n\" ]; then t=o; else continue; fi; " +
		"if [ -f \"$n\" ]; then z=$(wc -c < \"$n\" 2>/dev/null || echo 0); else z=0; fi; " +
		"if [ -x \"$n\" ]; then x=x; else x=-; fi; " +
		"printf '%s %s %s %s %s %s\\n' \"$t\" \"$z\" " +
		"\"$(stat -c %Y \"$n\" 2>/dev/null || echo 0)\" \"$x\" \"${#n}\" \"$n\"; done"
	ctx, cancel := l.ctx()
	defer cancel()
	out, status, err := l.exec(ctx, []string{cmd})
	if err != nil {
		return nil, err
	}
	if status != 0 {
		return nil, fmt.Errorf("%s: listing: status %d", p, status)
	}
	var entries []dirEntry
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		// TYPE SIZE MTIME X NAMELEN NAME: the name's length lets a name
		// with spaces come back whole.
		f := strings.SplitN(line, " ", 6)
		if len(f) != 6 || len(f[0]) != 1 || f[5] == "" {
			continue
		}
		var nameLen int
		if nameLen, err = strconv.Atoi(f[4]); err != nil || nameLen > len(f[5]) {
			continue
		}
		size, _ := strconv.ParseUint(f[1], 10, 64)
		mtime, _ := strconv.ParseInt(f[2], 10, 64)
		entries = append(entries, dirEntry{
			name: f[5][:nameLen], mode: dirMode(f[0][0], f[3] == "x"), size: size, mtime: mtime,
		})
	}
	l.listedMu.Lock()
	if l.listed == nil {
		l.listed = map[string][]dirEntry{}
	}
	l.listed[p] = entries
	l.listedMu.Unlock()
	return entries, nil
}

// dirMode is the mode a listing's type letter stands for, with the same
// permission bits stat gives: the kernel decides read, link or list by the
// type, and a read-only member grants nothing more. A name the member marks
// executable keeps its execute bit, so ls -l shows it and PATH lookup runs
// it; nothing is writable.
func dirMode(t byte, exec bool) uint32 {
	switch t {
	case 'd':
		return syscall.S_IFDIR | 0o555
	case 'l':
		return syscall.S_IFLNK | 0o777
	default:
		mode := uint32(syscall.S_IFREG | 0o444)
		if exec {
			mode |= 0o111
		}
		return mode
	}
}

// attr is stat, answered from a directory's listing when the parent was
// already listed: the listing carries each name's kind, size and time, so a
// client walking a tree costs one command per directory, not one per entry
// (row 10.9). A name the listing did not have (new since it ran) is stat'ed.
func (l *lightFS) attr(p string) (attr, error) {
	dir, name := path.Split(p)
	dir = strings.TrimSuffix(dir, "/")
	if dir == "" {
		dir = "/"
	}
	l.listedMu.Lock()
	entries, ok := l.listed[dir]
	l.listedMu.Unlock()
	if ok {
		for _, e := range entries {
			if e.name == name {
				return attr{mode: e.mode, size: e.size, mtime: e.mtime}, nil
			}
		}
	}
	return l.stat(p)
}

// dirEntry is one name of a listing with what stat would say about it: the
// kind in the kernel's mode bits, the size and the time.
type dirEntry struct {
	name  string
	mode  uint32
	size  uint64
	mtime int64
}

// readlink returns a link's target as the member shows it.
func (l *lightFS) readlink(p string) (string, error) {
	ctx, cancel := l.ctx()
	defer cancel()
	out, status, err := l.exec(ctx, []string{"readlink " + shellQuote(p)})
	if err != nil {
		return "", err
	}
	if status != 0 {
		return "", os.ErrInvalid
	}
	return strings.TrimSpace(string(out)), nil
}

// lightArgv is how a command runs on a light member: ssh for an ssh member, adb
// for a phone.
func lightArgv(m netfile.Machine, argv []string) []string {
	if m.ADB != "" {
		return append([]string{"adb", "-s", m.ADB, "shell"}, argv...)
	}
	return append([]string{
		"ssh",
		"-o", "ServerAliveInterval=5",
		"-o", "ServerAliveCountMax=3",
		"-o", "ConnectTimeout=10",
		m.Host,
	}, argv...)
}

// lightRunner runs a command on m and returns stdout and the exit status.
func lightRunner(m netfile.Machine) func(ctx context.Context, argv []string, stdin []byte) ([]byte, int, error) {
	return func(ctx context.Context, argv []string, stdin []byte) ([]byte, int, error) {
		full := lightArgv(m, argv)
		cmd := exec.CommandContext(ctx, full[0], full[1:]...)
		if stdin != nil {
			cmd.Stdin = strings.NewReader(string(stdin))
		}
		var out, errOut strings.Builder
		cmd.Stdout = &out
		cmd.Stderr = &errOut
		err := cmd.Run()
		if err != nil && ctx.Err() != nil {
			// Cut by the ctx: stallLimit, or the session ending. Only
			// the deadline is the member's fault; a canceled session
			// says so, so "context canceled" is not blamed on beta.
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				return []byte(out.String()), -1, &stallError{member: m.Name}
			}
			return []byte(out.String()), -1, ctx.Err()
		}
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return []byte(out.String()), exit.ExitCode(), nil
		}
		if err != nil {
			return []byte(out.String()), -1, err
		}
		return []byte(out.String()), 0, nil
	}
}

// lightMount starts a light member's FUSE mount at point and returns the wait
// for it to be gone. It runs in the mount holder, so every session of the
// network shares the one mount.
func lightMount(m netfile.Machine, point string) (func(), error) {
	fs := &lightFS{name: m.Name, run: lightRunner(m)}
	srv := newFuseServer(fs)
	if err := srv.mount(point, []string{"ro", "fsname=bssh:" + m.Name}); err != nil {
		return nil, fmt.Errorf("%s: mounting at %s: %w", m.Name, point, err)
	}
	var once sync.Once
	return func() { once.Do(func() { srv.unmount() }) }, nil
}

// lightMemberFrom reads the holder's arguments for a light mount: NAME SSH HOST
// or NAME ADB SERIAL.
func lightMemberFrom(args []string) (netfile.Machine, error) {
	if len(args) < 3 {
		return netfile.Machine{}, errors.New(HolderCommand + ": light needs a name, a kind and a destination")
	}
	m := netfile.Machine{Name: args[0], Kind: netfile.Light}
	switch args[1] {
	case "ADB":
		m.ADB = args[2]
		m.Host = "adb:" + args[2]
	case "SSH":
		m.Host = args[2]
	default:
		return netfile.Machine{}, fmt.Errorf("%s: light kind %q", HolderCommand, args[1])
	}
	return m, nil
}
