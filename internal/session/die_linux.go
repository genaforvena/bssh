//go:build linux

package session

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// dieWithParent makes the kernel kill a helper when bssh dies, even by
// SIGKILL: the helper hangs up when its parent goes away. Without it a
// crashed bssh leaves ssh and sshfs running with live mounts.
func dieWithParent(attr *syscall.SysProcAttr) {
	attr.Pdeathsig = unix.SIGKILL
}
