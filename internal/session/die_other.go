//go:build !linux

package session

import "syscall"

// dieWithParent is a no-op where the kernel has no parent-death signal; a
// closed session still stops its helpers in unmountAll.
func dieWithParent(*syscall.SysProcAttr) {}
