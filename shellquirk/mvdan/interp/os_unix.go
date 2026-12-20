// Copyright (c) 2017, Andrey Nering <andrey.nering@gmail.com>
// See LICENSE for licensing information

//go:build unix

package interp

import (
	"context"
	"errors"
	"os"
	"os/user"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"golang.org/x/sys/unix"
	"mvdan.cc/sh/v3/syntax"
)

func mkfifo(path string, mode uint32) error {
	return unix.Mkfifo(path, mode)
}

// processUmask returns the process's file mode creation mask.
func processUmask(lock *sync.Mutex) os.FileMode {
	lock.Lock()
	defer lock.Unlock()
	mask := unix.Umask(0)
	unix.Umask(mask)
	return os.FileMode(mask)
}

// setProcessUmask sets the process's file mode creation mask, so commands
// the shell starts inherit it.
func setProcessUmask(lock *sync.Mutex, mask os.FileMode) {
	lock.Lock()
	defer lock.Unlock()
	unix.Umask(int(mask))
}

// defaultAccess is similar to checking the permission bits from [io/fs.FileInfo],
// but it also takes into account the current user's role.
func defaultAccess(ctx context.Context, path string, mode AccessMode) error {
	return unix.Access(path, uint32(mode))
}

// unTestOwnOrGrp implements the -O and -G unary tests. If the file does not
// exist, or the current user cannot be retrieved, returns false.
func (r *Runner) unTestOwnOrGrp(ctx context.Context, op syntax.UnTestOperator, x string) bool {
	info, err := r.stat(ctx, x)
	if err != nil {
		return false
	}
	u, err := user.Current()
	if err != nil {
		return false
	}
	if op == syntax.TsUsrOwn {
		uid, _ := strconv.Atoi(u.Uid)
		return uint32(uid) == info.Sys().(*syscall.Stat_t).Uid
	}
	gid, _ := strconv.Atoi(u.Gid)
	return uint32(gid) == info.Sys().(*syscall.Stat_t).Gid
}

type waitStatus = syscall.WaitStatus

// isENOEXEC reports whether the kernel refused to execute a file
// with ENOEXEC, e.g. a script without a shebang line.
func isENOEXEC(err error) bool { return errors.Is(err, syscall.ENOEXEC) }

// isETXTBSY reports whether the kernel refused to execute a file
// with ETXTBSY, i.e. a process holds it open for writing.
func isETXTBSY(err error) bool { return errors.Is(err, syscall.ETXTBSY) }

// rlimit is one resource limit of the process: a soft and a hard value,
// RLIM_INFINITY for no limit.
type rlimit struct{ cur, max uint64 }

// resourceLimits maps the option letters dash's ulimit accepts to the
// resources they name, and the unit each one is reported in: kbytes for
// memory sizes, 512-byte blocks for file sizes and core dumps, plain counts
// for the rest. -r, the realtime priority, is only known where the platform
// has it, see resourceLimitsExtra.
var resourceLimits = map[byte]struct {
	resource int
	scale    uint64
}{
	't': {unix.RLIMIT_CPU, 1},
	'f': {unix.RLIMIT_FSIZE, 512},
	'd': {unix.RLIMIT_DATA, 1024},
	's': {unix.RLIMIT_STACK, 1024},
	'c': {unix.RLIMIT_CORE, 512},
	'm': {unix.RLIMIT_RSS, 1024},
	'l': {unix.RLIMIT_MEMLOCK, 1024},
	'p': {unix.RLIMIT_NPROC, 1},
	'n': {unix.RLIMIT_NOFILE, 1},
	'v': {unix.RLIMIT_AS, 1024},
}

// getResourceLimit returns the soft and hard limit of resource.
func getResourceLimit(resource int) (rlimit, error) {
	var rl unix.Rlimit
	if err := unix.Getrlimit(resource, &rl); err != nil {
		return rlimit{}, err
	}
	return rlimit{cur: rl.Cur, max: rl.Max}, nil
}

// setResourceLimit sets the soft (cur) and hard (max) limit of resource.
func setResourceLimit(resource int, rl rlimit) error {
	return unix.Setrlimit(resource, &unix.Rlimit{Cur: rl.cur, Max: rl.max})
}

// signalProcess sends sig to the process pid, as kill(1) does.
func (r *Runner) signalProcess(pid int, sig uint8) error {
	return unix.Kill(pid, unix.Signal(sig))
}

// processErrText is the syscall error as sh names it: "No such process",
// "Operation not permitted", or the error itself.
func processErrText(err error) string {
	switch {
	case errors.Is(err, syscall.ESRCH):
		return "No such process"
	case errors.Is(err, syscall.EPERM):
		return "Operation not permitted"
	}
	return err.Error()
}

// strerrorText is the C library's strerror text for an errno: dash prints it,
// capitalized ("Not a directory", "File name too long"), where Go's errno
// text is lower-case.
func strerrorText(err error) string {
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return ""
	}
	text := errno.Error() // "not a directory"
	if text == "" || text == "errno 0" {
		return ""
	}
	return strings.ToUpper(text[:1]) + text[1:]
}
