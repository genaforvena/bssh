package session

// Several sessions of one network run at the same time (design: Many sessions
// at once, acceptance row 9.2). sshfs stacks on a mount point, and unmounting
// removes the top layer, so a mount owned by one session cannot be unmounted by
// another without taking the other's view with it. Every mount is therefore
// owned by a holder: a detached bssh process that runs the sshfs and stays until
// the last session using it is gone. Sessions take a reference under an flock
// on a state file in the per-user temporary directory; the one that drops the
// last reference asks the holder to unmount and waits for it. A session killed
// with SIGKILL closes its connection to the holder, which counts as a drop, so
// nothing stays mounted after the last one, killed or not.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/genaforvena/bssh/internal/netfile"
	"golang.org/x/sys/unix"
)

// HolderCommand is the hidden subcommand the mount holder runs as. It is not a
// network name in practice, and it is not listed in the usage.
const HolderCommand = "__mount-holder"

// holderDialWait bounds a session's dial of a running holder: a holder that is
// unmounting a mount which stopped answering serves nothing for minutes, and a
// start must not wait that long (row 9.1's 20 s). A dial that gives up starts
// a new holder instead.
const holderDialWait = 3 * time.Second

// mountStateDir is where mount references live: under the user's temporary
// directory, one directory per user, so two users never share references and
// a stale one after a crash is only that user's.
func mountStateDir() string {
	return filepath.Join(os.TempDir(), "bssh-mounts-"+strconv.Itoa(os.Getuid()))
}

// mountPaths are the files of one mount's holder. key names the mount: a mount
// point, or a point and its member for a reverse mount.
type mountPaths struct {
	lock  string
	state string
	sock  string
	log   string
}

func pathsFor(key string) mountPaths {
	name := strings.TrimPrefix(key, "/")
	name = strings.ReplaceAll(name, "/", "_")
	dir := mountStateDir()
	return mountPaths{
		lock:  filepath.Join(dir, name+".lock"),
		state: filepath.Join(dir, name+".state"),
		sock:  filepath.Join(dir, name+".sock"),
		log:   filepath.Join(dir, name+".log"),
	}
}

// mountRefs is the state of one mount point: a reference count and the holder's
// pid, written only while holding the flock on the lock file.
type mountRefs struct {
	lock  *os.File
	state string
}

func openMountRefs(point string) (*mountRefs, error) {
	p := pathsFor(point)
	if err := os.MkdirAll(filepath.Dir(p.lock), 0o700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(p.lock, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	return &mountRefs{lock: lock, state: p.state}, nil
}

func (r *mountRefs) close() { _ = r.lock.Close() }

func (r *mountRefs) lockFile() error   { return unix.Flock(int(r.lock.Fd()), unix.LOCK_EX) }
func (r *mountRefs) unlockFile() error { return unix.Flock(int(r.lock.Fd()), unix.LOCK_UN) }

// read returns the count and holder pid; a missing state file is 0, 0.
func (r *mountRefs) read() (ref, pid int) {
	b, err := os.ReadFile(r.state)
	if err != nil {
		return 0, 0
	}
	f := strings.Fields(string(b))
	if len(f) != 2 {
		return 0, 0
	}
	ref, _ = strconv.Atoi(f[0])
	pid, _ = strconv.Atoi(f[1])
	return ref, pid
}

func (r *mountRefs) write(ref, pid int) error {
	if ref <= 0 {
		if err := os.Remove(r.state); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return os.WriteFile(r.state, []byte(fmt.Sprintf("%d %d\n", ref, pid)), 0o600)
}

// add changes the count by delta under the lock (it takes the lock itself;
// drop calls it while holding h.mu, not the file lock) and returns the new
// count. A non-zero pid replaces the holder pid.
func (r *mountRefs) add(delta, pid int) (int, error) {
	if err := r.lockFile(); err != nil {
		return 0, err
	}
	defer r.unlockFile() //nolint:errcheck // nothing left to report to
	ref, old := r.read()
	if pid != 0 {
		old = pid
	}
	ref += delta
	if ref < 0 {
		ref = 0
	}
	return ref, r.write(ref, old)
}

// addOwn changes the count by delta under the lock, but only while the state
// names own (or no holder): a stale holder whose state was cleared for a newer
// one must not count its sessions against the newer holder (#1124). It reports
// superseded, with the state untouched, when the pid there is another's.
func (r *mountRefs) addOwn(delta, own int) (ref int, superseded bool, err error) {
	if err := r.lockFile(); err != nil {
		return 0, false, err
	}
	defer r.unlockFile() //nolint:errcheck // nothing left to report to
	ref, pid := r.read()
	if pid != 0 && pid != own {
		return 0, true, nil
	}
	ref += delta
	if ref < 0 {
		ref = 0
	}
	return ref, false, r.write(ref, pid)
}

// processAlive reports whether pid is a running process.
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// sharedMount is one session's reference to a mount owned by a holder.
type sharedMount struct {
	point  string
	conn   net.Conn
	holder int    // the holder's pid
	log    string // the holder's log: a mount that failed says so there
}

// mountEnded is what a holder writes to its log when its mount process ended
// while the holder still serves: the mount will never appear, so a session
// waiting for it stops instead of spending the whole timeout.
const mountEnded = "mount ended"

// mountKey names one mount's holder state: the mount point, and the machine it
// is on, since /beta on one machine and /beta on another are two mounts. The
// network's name is not part of it: two sessions of one network share a mount
// (row 9.2), and two networks that name their members the same must not.
func mountKey(point string, args []string) string {
	switch {
	case len(args) > 1 && args[0] == "back":
		return point + "@" + args[1]
	case len(args) > 1 && args[0] == "nfs":
		return point + "@nfs:" + args[1]
	case len(args) > 1 && args[0] == "sshfs":
		// The sshfs arguments are HOST:/ POINT -f -o ...: the machine is the
		// first word, up to its ":/".
		return point + "@" + strings.TrimSuffix(args[1], ":/")
	}
	return point
}

// holderMember names the member a mount is on: the machine the args name (the
// nfs or back host, the sshfs source's host), or "" for a mount that is only
// this machine's. It is read from the args, not from the key: the key is a
// file name, and a back host may itself contain "@" or "/".
func holderMember(args []string) string {
	if len(args) > 1 {
		switch args[0] {
		case "back", "nfs":
			return args[1]
		case "sshfs":
			return strings.TrimSuffix(args[1], ":/")
		}
	}
	return ""
}

// pointOwner names the holder whose mount covers point, if any. The point is
// one name in /, shared by every network: a member of the same name in another
// network must not be served the first network's tree (the kernel refuses the
// second mount and the second holder read that as success). Only a mount at
// this machine's own point counts: the reverse kind mounts the driver on a
// member, where the same point is a different machine's.
func pointOwner(point, key string) (string, bool) {
	if !mountedAt(point, "/proc/self/mounts") {
		return "", false
	}
	return holderAt(point, key, mountStateDir())
}

// holderAt is pointOwner without the mount check: the live holder in dir whose
// key names point, other than key's own.
func holderAt(point, key, dir string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	own := filepath.Base(pathsFor(key).state)
	prefix := strings.ReplaceAll(strings.TrimPrefix(point, "/"), "/", "_")
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".state") || name == own {
			continue
		}
		stem := strings.TrimSuffix(name, ".state")
		if stem != prefix && !strings.HasPrefix(stem, prefix+"@") {
			continue
		}
		refs := &mountRefs{state: filepath.Join(dir, name)}
		if ref, pid := refs.read(); ref > 0 && processAlive(pid) {
			return holderLabel(stem), true
		}
	}
	return "", false
}

// mountedAt reports whether point is a mount point in the mount table at path.
func mountedAt(point, path string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) > 1 && unescapeMount(f[1]) == point {
			return true
		}
	}
	return false
}

// unescapeMount decodes the octal escapes (/proc/mounts writes a space as
// \040) of a mount table field.
func unescapeMount(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// holderLabel names the member a holder's key says, for a person: the machine
// part after "@", or the whole key for a point without one. It is only a
// message (holderAt's "already mounted by"): the member the checks use is
// holderMember(args), since a back host may itself contain "@".
func holderLabel(key string) string {
	if i := strings.IndexByte(key, '@'); i >= 0 {
		return key[i+1:]
	}
	return key
}

// mountSource is the source field of the topmost mount at point in the mount
// table at path, or "" when nothing is mounted there. A later line is a mount
// on top of an earlier one, so the last match is the one a path reaches.
func mountSource(point, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	src := ""
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) > 1 && unescapeMount(f[1]) == point {
			src = f[0]
		}
	}
	return src
}

// holderServesMount reports whether the mount now at point is the one the
// holder named by key made, rather than one a later holder made after that
// holder's mount went away. The member is what a key and a mount source share:
// the key's part after "@" (HOST for sshfs, nfs:..., or HIDE-less back), and
// the source's HOST before ":".
func holderServesMount(key, src string) bool {
	if src == "" {
		return false
	}
	want := holderLabel(key)
	if i := strings.IndexByte(src, ':'); i >= 0 {
		return src[:i] == want
	}
	return src == want
}

// holderReuseServes reports whether a running holder for key may be reused:
// the mount now at point must be its own. A forward sshfs mount's source in
// this machine's table is HOST:/, so it is checked there. A back or nfs mount
// is this machine's at point on the member: its source there (dummy:/, the
// loopback export) names no member, so the member itself is asked, over its
// sshd, within mountWait (remotelyMounted).
func holderReuseServes(key, point string, args []string) bool {
	switch {
	case len(args) > 0 && args[0] == "sshfs":
		return holderServesMount(key, mountSource(point, "/proc/self/mounts"))
	case len(args) > 0 && (args[0] == "back" || args[0] == "nfs"):
		return remotelyMounted(holderMember(args), point)
	}
	return true
}

// forwardMounted reports whether m's mount is here, within mountWait: the
// session's own table says so as soon as the holder's sshfs has mounted.
// The mount table is a file the kernel fills in, so this is a read, not a
// dial to the member: a forward mount that never appears (the sshfs failed,
// or the harness forbids FUSE) is found without waiting on the network.
//
// A holder whose mount process died at once (no FUSE, a member that dropped
// after the probe) keeps serving its socket, but the mount will never appear:
// mountFailed is checked each round, so the wait ends on the holder's own
// word instead of spending the timeout on a certain failure.
func forwardMounted(m *sharedMount) bool {
	deadline := time.Now().Add(mountWait)
	for {
		if mountedAt(m.point, "/proc/self/mounts") {
			return true
		}
		if mountFailed(m) {
			return false
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// remotelyMounted asks host, over ssh within mountWait, whether point is a
// mount point there. A host that does not answer is not mounted: a holder for
// it serves nothing, and a session must not wait on it (a mount whose machine
// went away keeps its ssh forever).
//
// The check is the member's own mount listing, not mountpoint(1): macOS 10.13
// has no mountpoint, and the Darwin member's mount is the NFS one this exists
// for. /proc/self/mounts is read where there is one; where there is not (macOS
// has no /proc) `mount` is read, its "SOURCE on POINT (type...)" lines, and
// /etc/mtab too, since the NFS client records its mount there. A member with
// none of them (or one that does not answer) is not mounted.
// The point is passed as the shell's own word, not pasted into the command.
func remotelyMounted(host, point string) bool {
	if host == "" || point == "" {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), mountWait)
	defer cancel()
	// #nosec G204 -- host is the network file's SSH destination; the command is fixed and the point is quoted.
	p := shellQuote(point)
	probe := "if [ -r /proc/self/mounts ]; then grep -qsF -- " + shellQuote(" "+point+" ") + " /proc/self/mounts; " +
		"else mount | grep -qF -- " + p + " || { [ -r /etc/mtab ] && grep -qF -- " + p + " /etc/mtab; }; fi"
	return exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", host, probe).Run() == nil
}

// acquireMount takes a reference to point's mount, starting a holder with
// args (the mount kind followed by its own arguments) when none is running.
func acquireMount(point string, args []string) (*sharedMount, error) {
	key := mountKey(point, args)
	p := pathsFor(key)
	refs, err := openMountRefs(key)
	if err != nil {
		return nil, err
	}
	defer refs.close()

	if err := refs.lockFile(); err != nil {
		return nil, err
	}
	ref, pid := refs.read()
	// A holder whose mount went away (the sshfs died and was unmounted, or a
	// session lazily unmounted the point) still runs and answers, but serves
	// nothing: a session attached to it would find a missing directory and,
	// when it ended, unmount whatever a later holder mounted there (measured
	// for row 9.9). The live mount's source names its member, so the holder is
	// reused only while the mount at the point is its own.
	serves := holderReuseServes(key, point, args)
	if ref > 0 && processAlive(pid) && serves {
		if err := refs.write(ref+1, pid); err != nil {
			_ = refs.unlockFile()
			return nil, err
		}
		_ = refs.unlockFile()
		// Bounded, not mountWait: a holder busy unmounting a mount that stopped
		// answering serves nothing for minutes, and a session start must not
		// wait on it (row 9.1's 20 s). A dial that times out means no usable
		// holder, and one below is started instead.
		conn, err := waitDial(p.sock, holderDialWait)
		if err == nil {
			return &sharedMount{point: point, conn: conn, holder: pid, log: p.log}, nil
		}
		// The holder went away between the check and the dial: give the
		// reference back and start a fresh one below.
		_, _ = refs.add(-1, 0)
		if err := refs.lockFile(); err != nil {
			return nil, err
		}
	}
	// A holder that is alive but serves nothing keeps its pid in the state:
	// a holder started below would read that pid in RunHolder, take it for a
	// newer holder and exit without serving a socket, and the session would
	// fail on a dial error that names nothing (#1121: two runs at once).
	// Clearing the state makes it drop its reference and end; a mount it
	// still had is not unmounted by it, since it does not own the point.
	if _, _, err = releaseStaleHolder(refs, ref, pid); err != nil {
		_ = refs.unlockFile()
		return nil, err
	}
	// The lock stays held from the stale-state read until the new holder's
	// pid is written: a holder started for a dead one reads the state in
	// RunHolder and must see its own pid there, not the dead one's, or it
	// exits as "a newer holder took over" and no socket is ever served.
	// It is released before the dial: the holder needs it to serve.
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	logf, err := os.OpenFile(p.log, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	defer logf.Close() //nolint:errcheck // the holder keeps its own copy
	_ = os.Remove(p.sock)
	cmd := exec.Command(exe, append([]string{HolderCommand, point}, args...)...)
	// The holder outlives the session that started it: no parent-death signal,
	// and its own session so a terminal's signals do not reach it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.Stdout = logf
	cmd.Stderr = logf
	if err := cmd.Start(); err != nil {
		_ = refs.unlockFile()
		return nil, err
	}
	holderPID := cmd.Process.Pid
	_ = cmd.Process.Release()
	if err := refs.write(1, holderPID); err != nil {
		_ = refs.unlockFile()
		return nil, err
	}
	_ = refs.unlockFile()

	conn, err := waitDial(p.sock, mountWait)
	if err != nil {
		// A holder that never served and logged nothing is named with its
		// pid: a raw dial error says nothing a person can act on (#1121).
		if why := logTail(p.log, nil); why != "" {
			return nil, fmt.Errorf("%s: %s", point, why)
		}
		if processAlive(holderPID) {
			return nil, fmt.Errorf("%s: mount holder %d is not serving it (no socket); end it with kill %d and try again", point, holderPID, holderPID)
		}
		return nil, fmt.Errorf("%s: the mount holder ended without serving it (no socket); try again", point)
	}
	return &sharedMount{point: point, conn: conn, holder: holderPID, log: p.log}, nil
}

// releaseStaleHolder clears the state of a holder that is alive but serves
// nothing, so a new holder's pid can be written there. Without it the new
// holder reads the old pid in RunHolder, takes it for a newer holder and exits
// without serving a socket, and the session fails on a dial error that names
// nothing (#1121: two runs at once). The old holder, on its next drop, reads a
// zero count and ends; a mount it still had is not unmounted by it, since
// ownsMount is false for a mount that went away. It returns the state to use
// for the new holder: zero.
func releaseStaleHolder(refs *mountRefs, ref, pid int) (int, int, error) {
	if ref <= 0 || !processAlive(pid) {
		return ref, pid, nil
	}
	if err := refs.write(0, 0); err != nil {
		return ref, pid, err
	}
	return 0, 0, nil
}

// mountFailed reports whether m's holder logged that its mount process ended
// before the mount appeared.
func mountFailed(m *sharedMount) bool {
	if m.log == "" {
		return false
	}
	b, err := os.ReadFile(m.log)
	return err == nil && strings.Contains(string(b), mountEnded)
}

// waitDial connects to a holder's socket until it answers or the deadline.
func waitDial(sock string, timeout time.Duration) (net.Conn, error) {
	deadline := time.Now().Add(timeout)
	for {
		conn, err := net.Dial("unix", sock)
		if err == nil {
			return conn, nil
		}
		if time.Now().After(deadline) {
			return nil, err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// logTail is the holder's last logged line, else the fallback error (empty
// when there is none).
func logTail(path string, fallback error) string {
	none := func() string { return "" }
	last := none
	if fallback != nil {
		last = fallback.Error
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return last()
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	if line := strings.TrimSpace(lines[len(lines)-1]); line != "" {
		return line
	}
	return last()
}

// WhyMountFailed is the holder's log as one short line for a person: the
// mount's own reason, with the trailing "mount ended" marker dropped, since
// the caller is already saying the mount did not appear. Empty when the log
// says nothing.
func WhyMountFailed(log string) string {
	b, err := os.ReadFile(log)
	if err != nil {
		return ""
	}
	var kept []string
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line == mountEnded || line == "bssh: "+mountEnded {
			continue
		}
		kept = append(kept, line)
	}
	if len(kept) == 0 {
		return ""
	}
	return kept[len(kept)-1]
}

// close drops this session's reference. The one that drops the last asks the
// holder to unmount and waits for it to exit, so a normal end leaves nothing
// mounted when it returns.
func (m *sharedMount) close() error {
	if m.conn == nil {
		return nil
	}
	_ = m.conn.SetDeadline(time.Now().Add(mountWait))
	_, werr := m.conn.Write([]byte("q\n"))
	var reply string
	if werr == nil {
		buf := make([]byte, 64)
		for {
			n, err := m.conn.Read(buf)
			reply += string(buf[:n])
			if err != nil || strings.Contains(reply, "\n") {
				break
			}
		}
	}
	cerr := m.conn.Close()
	m.conn = nil
	// The holder is gone (a write error, or it closed the connection without
	// a word): not this session's error, the next session starts a fresh one.
	// "busy" means another session still uses the mount: keep it.
	switch {
	case werr != nil || strings.Contains(reply, "busy") || (reply == "" && cerr == nil):
	case !strings.Contains(reply, "done"):
		return fmt.Errorf("unmounting %s: the mount holder did not answer: %q", m.point, reply)
	}
	return nil //nolint:nilerr // the holder is gone; closing the connection already dropped the reference
}

// RunHolder is the hidden subcommand: it owns one mount until the last
// session drops it. args are the mount point, the kind of mount, and the
// arguments of that kind:
//
//	POINT sshfs SSHFS-ARGS...
//	POINT nfs HOST HIDE...
//	POINT back HOST HIDE...
//
// The NFS kind gives HOST this machine at POINT over NFS. The back kind gives
// it at POINT through sshfs -o passive on HOST, whose SFTP end this holder
// serves itself. HIDE is the member names left out of the served tree.
func RunHolder(args []string) error {
	if len(args) < 3 {
		return errors.New(HolderCommand + ": mount point, kind and its arguments are required")
	}
	point, kind, rest := args[0], args[1], args[2:]
	key := mountKey(point, args[1:])
	p := pathsFor(key)
	refs, err := openMountRefs(key)
	if err != nil {
		return err
	}
	defer refs.close()
	if err := refs.lockFile(); err != nil {
		return err
	}
	ref, pid := refs.read()
	// A member of the same name in another network must not be served the
	// first network's tree: the point is one name in /, the kernel refuses
	// the second mount there, and this holder used to read that as success.
	// Refuse it here, before anything is mounted, while the state lock is
	// held so no other holder can start meanwhile.
	other, taken := pointOwner(point, key)
	_ = refs.unlockFile()
	if taken {
		return fmt.Errorf("%s is already mounted by %s; unmount it or use one network", point, other)
	}
	if ref < 1 || pid != os.Getpid() {
		// A newer holder took over; this one has nothing.
		return nil
	}
	// Go's unix listener removes its path on Close, which would delete a
	// newer holder's socket (row 10.2: the next session then dials nothing).
	// Unlink is set to false, and this holder removes only its own file.
	_ = os.Remove(p.sock)
	ln, err := net.Listen("unix", p.sock)
	if err != nil {
		return err
	}
	defer ln.Close() //nolint:errcheck // the files are removed below, under the state lock
	if ul, ok := ln.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}

	var stop func()
	switch kind {
	case "sshfs":
		stop, err = startSSHFS(rest)
	case "light":
		var m netfile.Machine
		m, err = lightMemberFrom(rest)
		if err == nil {
			stop, err = lightMount(m, point)
		}
	case "nfs":
		if len(rest) < 1 {
			err = errors.New(HolderCommand + ": nfs needs a host")
		} else {
			stop, err = startNFS(rest[0], point, rest[1:])
		}
	case "back":
		if len(rest) < 1 {
			err = errors.New(HolderCommand + ": back needs a host")
		} else {
			stop, err = startBack(rest[0], point, rest[1:])
		}
	default:
		err = fmt.Errorf("%s: unknown mount kind %q", HolderCommand, kind)
	}
	if err != nil {
		return err
	}

	var host string
	if kind == "back" || kind == "nfs" {
		host = rest[0]
	}
	h := &holder{
		point: point, key: key, paths: p, refs: refs, stop: stop, ln: ln, host: host,
		light: kind == "light", forward: kind == "sshfs",
	}
	return h.serve()
}

// startSSHFS mounts args (sshfs's own arguments, starting with the remote and
// the point) and returns the wait for it to end. sshfs's end is logged even
// when nobody asked for an unmount: a holder whose mount died at once still
// serves its socket, and a session waiting for the mount reads that line and
// stops instead of spending its whole timeout.
func startSSHFS(args []string) (func(), error) {
	sshfsBin, err := exec.LookPath("sshfs")
	if err != nil {
		return nil, err
	}
	// #nosec G204 -- args come from bssh's own mount code.
	sshfs := exec.Command(sshfsBin, args...)
	sshfs.SysProcAttr = childAttr()
	sshfs.Stdout = os.Stdout
	sshfs.Stderr = os.Stderr
	if err := sshfs.Start(); err != nil {
		return nil, err
	}
	done := make(chan struct{})
	go func() {
		_ = sshfs.Wait()
		fmt.Fprintf(os.Stderr, "bssh: %s\n", mountEnded)
		close(done)
	}()
	return func() { <-done }, nil
}

// startBack gives host this machine at point: ssh runs sshfs -o passive there,
// and this side serves its channel as an SFTP server over /. hide is the member
// names left out of the served tree (row 4.4: a member must not see itself
// through the driver). It returns the wait for the mount to end after it is
// unmounted.
func startBack(host, point string, hide []string) (func(), error) {
	ctx, cancel := context.WithCancel(context.Background())
	// #nosec G204 -- host is the network file's SSH destination; point is a validated member name.
	cmd := exec.CommandContext(ctx, "ssh", host, "sshfs", "-o", "passive", "dummy:/", point)
	cmd.SysProcAttr = childAttr()
	toRemote, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	fromRemote, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	errBuf := &mountErrBuffer{out: os.Stderr}
	cmd.Stderr = errBuf
	if err := cmd.Start(); err != nil {
		cancel()
		return nil, fmt.Errorf("ssh %s: %w", host, err)
	}
	go func() {
		// The member's sshfs ends when its mount does or the channel
		// closes; a server error is not a reason to end anything here.
		_ = serveSFTP(channel{r: fromRemote, w: toRemote}, hideList(hide))
	}()
	if err := waitMount(ctx, host, point, errBuf); err != nil {
		cancel()
		_ = cmd.Wait()
		return nil, err
	}
	return func() {
		// Closing the channel unmounts the member's sshfs; ssh then ends.
		cancel()
		_ = cmd.Wait()
	}, nil
}

// holder owns one mount: it serves the sessions attached to it and unmounts
// when the last one is gone.
type holder struct {
	point   string
	key     string // the mount state key: the point, and for a reverse mount its member
	paths   mountPaths
	refs    *mountRefs
	stop    func() // waits for the mount's process to end after the unmount
	host    string // the member a back or nfs mount is on; "" for the others
	ln      net.Listener
	light   bool // stop is the FUSE server, which unmounts itself
	forward bool // the mount is sshfs HOST:/ at the point, whose source names its member

	mu    sync.Mutex
	done  bool
	conns map[net.Conn]struct{} // attached sessions, closed when a signal ends the holder
}

func (h *holder) serve() error {
	// A terminating signal (a service stop, a kill of the holder) ends the
	// mount as the last drop does, instead of the process ending at once and
	// leaving the mount and the state files behind. SIGKILL cannot be caught;
	// the kernel's lazy unmount of the dead sshfs is the fallback for it.
	end := make(chan os.Signal, 1)
	signal.Notify(end, syscall.SIGTERM, syscall.SIGHUP)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		if _, ok := <-end; ok {
			h.endOnSignal()
		}
	}()
	var wg sync.WaitGroup
	for {
		conn, err := h.ln.Accept()
		if err != nil {
			break
		}
		if !h.track(conn) {
			// The holder ended between the accept and this line (the last
			// drop or a signal): its mount is stopped or going, and a
			// session served now would read a dead mount. Refuse it and
			// stop accepting: the listener is closed.
			_ = conn.Close()
			break
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			h.session(conn)
		}()
	}
	signal.Stop(end)
	close(end) // ends the signal goroutine
	<-ended
	wg.Wait()
	// Accept fails only when the listener is closed, which the last drop or a
	// signal does: nothing left to serve is not an error.
	return nil //nolint:nilerr // see above
}

// endOnSignal ends the holder on a terminating signal: it unmounts and removes
// its files as the last drop would, then closes the attached sessions, which
// are served by a mount that is going away. A service stop must not leave the
// mount mounted until the kernel's lazy cleanup.
func (h *holder) endOnSignal() {
	h.mu.Lock()
	finish := func() {}
	if !h.done {
		finish = h.takeLocked()
	}
	conns := make([]net.Conn, 0, len(h.conns))
	for c := range h.conns {
		conns = append(conns, c)
	}
	h.mu.Unlock()
	finish()
	for _, c := range conns {
		_ = c.Close()
	}
}

// track records an attached session's connection so a signal can close it. It
// reports false, tracking nothing, once the holder has ended: serve accepts
// without the lock a drop holds, so a connection can arrive after the last
// drop's finish, and serving it would mean serving a stopped mount.
func (h *holder) track(conn net.Conn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.done {
		return false
	}
	if h.conns == nil {
		h.conns = map[net.Conn]struct{}{}
	}
	h.conns[conn] = struct{}{}
	return true
}

func (h *holder) untrack(conn net.Conn) {
	h.mu.Lock()
	delete(h.conns, conn)
	h.mu.Unlock()
}

// session serves one attached session: "q" asks for a drop with a reply, and
// a closed connection (a killed session) is a drop without one. The connection
// is untracked before the drop, so drop sees only the sessions still attached.
func (h *holder) session(conn net.Conn) {
	defer conn.Close() //nolint:errcheck // the session's end
	buf := make([]byte, 64)
	for {
		n, err := conn.Read(buf)
		if n > 0 && strings.Contains(string(buf[:n]), "q") {
			h.untrack(conn)
			last, finish := h.drop()
			if last {
				// Answer first: unmounting can take a while, and the
				// session waits for this line. Then finish it here, not in
				// the goroutine: serve waits for this goroutine before the
				// process exits.
				_, _ = conn.Write([]byte("done\n"))
				finish()
				return
			}
			_, _ = conn.Write([]byte("busy\n"))
			// One attachment is one reference: it is dropped now, and the
			// session's close of the connection must not drop it again.
			return
		}
		if err != nil {
			h.untrack(conn)
			if last, finish := h.drop(); last {
				finish()
			}
			return
		}
	}
}

// drop removes one reference. It reports whether this call ended the holder's
// last reference, and if so returns finish, which unmounts and exits: the
// caller answers the session first, since unmounting can take a while.
func (h *holder) drop() (last bool, finish func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.done {
		return true, func() {}
	}
	ref, superseded, err := h.refs.addOwn(-1, os.Getpid())
	if superseded {
		// A newer holder owns the state. This one serves the sessions still
		// attached to it, but once none are left it has nothing more: it ends
		// without touching the newer holder's files or mount (#1124).
		if len(h.conns) > 0 {
			return false, nil
		}
		h.done = true
		return true, h.supersededFinishLocked()
	}
	if err != nil || ref > 0 {
		return false, nil
	}
	if n := len(h.conns); n > 0 {
		// Its count was cleared while sessions were still attached: the
		// state now counts the newer holder's sessions, so an old session's
		// drop must not be taken for the last reference. Serve the attached
		// ones to their end first.
		return false, nil
	}
	return true, h.takeLocked()
}

// takeLocked marks the holder as ending and returns the finish that unmounts
// and cleans up. The caller holds h.mu and has established that no reference
// is left (drop) or that a signal ends the holder anyway.
func (h *holder) takeLocked() func() {
	h.done = true
	// The count is zero and this holder owns the drop. Keep the state lock
	// held through the unmount: a session starting a new holder waits on it,
	// so it cannot mount the point before this unmount is done (its mount
	// would be torn down by this one). The state is cleared here too, so a
	// session never reads this dead holder's pid as alive (its pid could be
	// reused).
	if err := h.refs.lockFile(); err != nil {
		return func() { _ = h.ln.Close() }
	}
	stateErr := h.refs.write(0, 0)
	return func() {
		defer h.refs.unlockFile() //nolint:errcheck // nothing left to report to
		// A light member's stop is the FUSE server, which unmounts
		// itself: an extra fusermount here would only race it.
		if h.needsUnmount() && h.ownsMount() {
			// Lazy: unmounting a mount whose machine went away waits for the
			// server forever with a plain unmount, and this holder is the last
			// one: nobody is served by the mount any more, and the session
			// that found it dead already named it. The bound is for a kernel
			// that will not let go at all: the holder is unblocked either way.
			if err := unmountLazyWithin(h.point, unmountWait); err != nil {
				fmt.Fprintf(os.Stderr, "bssh: unmounting %s: %v\n", h.point, err)
			}
		}
		h.stop()
		h.removeFilesLocked(stateErr)
		_ = h.ln.Close()
	}
}

// supersededFinishLocked ends a holder whose state a newer holder owns. It
// removes no files and unmounts nothing: both belong to the newer holder now
// (#1124, row 9.9). Its mount process is waited for, but not forever: while a
// newer mount covers this one, this holder's sshfs may still serve underneath
// it, and ending it would unmount the newer mount. The kernel's cleanup of a
// dead sshfs is the fallback.
func (h *holder) supersededFinishLocked() func() {
	return func() {
		_ = h.ln.Close()
		ended := make(chan struct{})
		go func() {
			h.stop()
			close(ended)
		}()
		select {
		case <-ended:
		case <-time.After(holderDialWait):
		}
	}
}

// ownsMount reports whether the mount now at the holder's point is the one
// this holder made. A holder whose mount went away behind it (a lazy unmount
// when the sshfs died) must not unmount a later holder's mount at the same
// point: measured for row 9.9, where ending the stale holder's session tore
// down the second network's mount. The forward sshfs mount is checked in this
// machine's table, as in holderReuseServes; a back or nfs mount is checked on
// the member instead (remotelyMounted), since its source names no member here.
func (h *holder) ownsMount() bool {
	switch {
	case h.forward:
		return holderServesMount(h.key, mountSource(h.point, "/proc/self/mounts"))
	case h.host != "":
		return remotelyMounted(h.host, h.point)
	}
	return true
}

// needsUnmount reports whether the mount's process must be unmounted before
// stop waits for it. A light member's stop is the FUSE server: it unmounts
// itself.
func (h *holder) needsUnmount() bool { return !h.light }

// removeFilesLocked deletes the holder's socket, state, log and lock, under the
// state lock drop took. A newer holder may have written its pid there since
// this holder's state was cleared (releaseStaleHolder, #1124): the files are
// this holder's only while the state still names it, or names nothing (the
// dead-pid case this cleanup exists for).
func (h *holder) removeFilesLocked(stateErr error) {
	_, pid := h.refs.read()
	if pid != 0 && pid != os.Getpid() {
		return
	}
	_ = os.Remove(h.paths.sock)
	_ = os.Remove(h.paths.log)
	if stateErr != nil {
		_ = os.Remove(h.paths.state)
	}
	// The lock file goes too: keeping it left one file per mount point ever
	// touched -- every t.TempDir() of a test, forever, unbounded -- in the
	// user's /tmp. A new holder creates it again under the same path.
	_ = os.Remove(h.paths.lock)
}
