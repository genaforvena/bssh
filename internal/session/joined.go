package session

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/genaforvena/bssh/internal/join"
	"github.com/genaforvena/bssh/internal/netfile"
)

// NotJoinedError is a network whose /<name> entries are missing: the join that
// creates them has not run (or stopped half way). Missing holds "member:/name"
// for each entry a member lacks, in check order.
type NotJoinedError struct {
	Network string
	Missing []string
}

func (e *NotJoinedError) Error() string {
	return fmt.Sprintf("%s is not joined yet (%s missing); run %s%s",
		e.Network, strings.Join(e.Missing, ", "), JoinHint(e.Network), JoinNote())
}

// JoinHint is what to run to finish a join. In a mind's wake (BSSH_NO_JOIN=1)
// bssh itself refuses join (#843 asked for the error to say so): the command
// stays exactly what a person types, and JoinNote carries the reason after it
// (DM #1173: the reason inside the backticks was copied as join arguments).
func JoinHint(network string) string {
	return "bssh join " + network
}

// JoinNote is why JoinHint may not be run here, worded for after the command.
// Empty outside a wake.
func JoinNote() string {
	if os.Getenv("BSSH_NO_JOIN") != "" {
		return " (join is the owner's act here, BSSH_NO_JOIN=1: run it from the owner's shell)"
	}
	return ""
}

// CheckJoined is checkJoined for callers outside the session, such as
// `bssh show`, which reports each member's state without opening a session.
func CheckJoined(ctx context.Context, n *netfile.Network, runnerFor func(netfile.Machine) join.Runner) error {
	return checkJoined(ctx, n, runnerFor, nil)
}

// checkJoined is the preflight every session runs before it mounts anything: on
// every member, each machine of the network must already have its /<name>
// entry, which is what `bssh join` creates. A half-joined network is named as
// such, with the command that finishes it, instead of failing later with a
// mount error nobody can act on (acceptance row 7.3).
//
// A member that is offline is skipped: it cannot be asked, its absence is
// already named in one line, and the session opens with the others (row 9.1).
//
// runnerFor is join.SSHRunner outside tests, so the check makes no
// real connection in a unit test.
func checkJoined(ctx context.Context, n *netfile.Network, runnerFor func(netfile.Machine) join.Runner, offline map[string]bool) error {
	var missing []string
	for _, m := range n.Machines {
		if m.Light() || offline[m.Name] {
			continue // a light member is never joined; an offline one cannot be asked
		}
		// Only what a session would mount matters: the local machine's own
		// filesystem is already there under its real paths, so /<local> is
		// neither mounted nor needed. Requiring it refused a one-machine
		// network that never needed a join at all.
		script := ""
		for _, other := range n.Machines {
			if other.Name == m.Name && (m.Local() || m.Light()) {
				continue
			}
			if other.Light() {
				// A light member is never joined: nothing creates its
				// /<name> on anyone, so requiring it would refuse every
				// network with one.
				continue
			}
			if offline[other.Name] {
				// Its name cannot be checked: a stat of /<name> hangs on
				// a dead mount left by an earlier session (30 s per
				// command, #784), and an offline member is already named
				// and left out of the session (row 9.1). A session started
				// after it returns checks it again.
				continue
			}
			p := "/" + other.Name
			script += "if [ ! -e " + p + " ] && [ ! -L " + p + " ]; then echo " + other.Name + "; fi\n"
		}
		if script == "" {
			continue
		}
		out, err := runnerFor(m)(ctx, script, "sh")
		if err != nil {
			return fmt.Errorf("checking %s: %w", m.Name, loginHint(err, m.Name))
		}
		for _, name := range strings.Fields(out) {
			if line := deadMountAt("/" + name); line != "" {
				// Not missing: a mount is there but nothing can be read
				// through it. "run bssh join" would send the user to a
				// command that cannot help. One line for it everywhere:
				// the show pane and the docs had the owner hint a wake's
				// `cd` lacked (DM #1275).
				return errors.New(line)
			}
			missing = append(missing, m.Name+":/"+name)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return &NotJoinedError{Network: n.Name, Missing: missing}
}

// deadMount reports whether p is there but unusable: stat fails with
// anything but not-exist (a dead sshfs answers EIO, a hung one never answers).
// The missing-name probe sees such a path as absent, so without this the user
// is told to run a join that would find the path taken and change nothing.
// A plain missing path is not a dead mount: that is what join creates.
func deadMount(p string) bool {
	err := statWithin(p, 5*time.Second)
	return err != nil && !errors.Is(err, fs.ErrNotExist)
}

// DeadMount is deadMount for a caller outside the session that must say the
// same thing before it dials: empty when p is usable, else the dead-mount
// line (with its unmount, or whom to ask in a wake) for p's name.
func DeadMount(p string) string {
	if !deadMount(p) {
		return ""
	}
	return deadMountError{name: strings.TrimPrefix(p, "/")}.Error()
}

// deadMountAt is DeadMount as checkJoined uses it: a test replaces it to put
// a dead mount under a member without writing to /.
var deadMountAt = DeadMount

// statWithin is os.Stat, given up on after d: a hung FUSE mount can block a
// stat forever, and a message that never comes is worse than "not answering".
func statWithin(p string, d time.Duration) error {
	done := make(chan error, 1)
	go func() {
		_, err := os.Stat(p)
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(d):
		return fmt.Errorf("%s: no answer after %s", p, d)
	}
}

// loginHint turns a member's login failure into what to type. ssh in
// BatchMode refuses a machine that wants a password ("Permission denied
// (publickey,password)") instead of asking, and its raw text names no fix; the
// join that would take a new key is named after the member. Without a
// terminal the join's own sudo prompt is impossible too, so the message then
// says to run it from one.
func loginHint(err error, member string) error {
	if !strings.Contains(err.Error(), "Permission denied") {
		return err
	}
	hint := fmt.Sprintf("; the key was refused (the member may want a password): run bssh join %s", member)
	if !isTerminal(os.Stdin) {
		hint += " from a terminal"
	}
	return fmt.Errorf("%w%s", err, hint)
}

// sshfsHint is what a missing sshfs is called in an error, with the install
// command for the two platforms the design names (row 7.3).
const sshfsHint = "sshfs is not installed; install it (Debian/Ubuntu: sudo apt install sshfs, macOS: brew install macfuse sshfs)"

// checkSSHFS fails early, before anything is mounted, when the local machine
// has no sshfs and there is something to mount: a one-machine network on this
// machine mounts nothing and must behave like sh (design rule 5), so it needs
// no sshfs. Otherwise every mount would fail one by one with a bare
// "executable file not found".
func checkSSHFS(n *netfile.Network) error {
	if !hasRemote(n) {
		return nil
	}
	if _, err := exec.LookPath("sshfs"); err != nil {
		return errors.New(sshfsHint)
	}
	return nil
}

// hasRemote reports whether any member of the network is reached over ssh,
// i.e. whether the session mounts anything at all.
func hasRemote(n *netfile.Network) bool {
	for _, m := range n.Machines {
		if !m.Local() && !m.Light() {
			return true
		}
	}
	return false
}
