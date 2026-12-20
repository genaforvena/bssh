// Copyright (c) 2017, Andrey Nering <andrey.nering@gmail.com>
// See LICENSE for licensing information

//go:build !unix

package interp

import (
	"context"
	"fmt"
	"os"
	"sync"

	"mvdan.cc/sh/v3/syntax"
)

func mkfifo(path string, mode uint32) error {
	return fmt.Errorf("unsupported")
}

// defaultAccess attempts to emulate access(2) on Windows.
// Windows seems to have a different system of permissions than Unix,
// so for now just rely on what [io/fs.FileInfo] gives us
// via the stat handler.
func defaultAccess(ctx context.Context, path string, mode AccessMode) error {
	info, err := HandlerCtx(ctx).runner.statHandler(ctx, path, false)
	if err != nil {
		return err
	}
	m := info.Mode()
	if mode&AccessRead != 0 && m&0o400 == 0 {
		return fmt.Errorf("file is not readable")
	}
	if mode&AccessWrite != 0 && m&0o200 == 0 {
		return fmt.Errorf("file is not writable")
	}
	if mode&AccessExec != 0 && m&0o100 == 0 {
		return fmt.Errorf("file is not executable")
	}
	return nil
}

// unTestOwnOrGrp panics. Under Unix, it implements the -O and -G unary tests,
// but under Windows, it's unclear how to implement those tests, since Windows
// doesn't have the concept of a file owner, just ACLs, and it's unclear how
// to map the one to the other.
func (r *Runner) unTestOwnOrGrp(ctx context.Context, op syntax.UnTestOperator, x string) bool {
	r.errf("unsupported unary test op: %v\n", op)
	return false
}

// waitStatus is a no-op on plan9 and windows.
type waitStatus struct{}

// isENOEXEC is a no-op on plan9 and windows.
func isENOEXEC(err error) bool { return false }

// isETXTBSY is a no-op on plan9 and windows.
func isETXTBSY(err error) bool { return false }

func (waitStatus) Signaled() bool { return false }
func (waitStatus) Signal() int    { return 0 }

// processUmask returns the default mask: windows and plan9 have none.
func processUmask(*sync.Mutex) os.FileMode { return 0o022 }

// setProcessUmask keeps the mask in the shell only: windows and plan9 have
// no process mask for commands to inherit.
func setProcessUmask(*sync.Mutex, os.FileMode) {}

// rlimit is one resource limit of the process.
type rlimit struct{ cur, max uint64 }

// resourceLimits is empty: windows and plan9 have no ulimit resources.
var resourceLimits = map[byte]struct {
	resource int
	scale    uint64
}{}

// getResourceLimit reports every limit as unsupported on plan9 and windows.
func getResourceLimit(int) (rlimit, error) { return rlimit{}, fmt.Errorf("unsupported") }

// setResourceLimit reports every limit as unsupported on plan9 and windows.
func setResourceLimit(int, rlimit) error { return fmt.Errorf("unsupported") }

// signalProcess is unsupported on plan9 and windows.
func (r *Runner) signalProcess(int, uint8) error { return fmt.Errorf("unsupported") }

// processErrText is the error as sh names it; no names are known here.
func processErrText(err error) string { return err.Error() }

// strerrorText is not available here: there is no errno table to name.
func strerrorText(error) string { return "" }
