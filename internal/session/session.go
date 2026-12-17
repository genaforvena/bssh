// Package session opens a bssh shell: every remote machine of the network is
// mounted at /<name> with sshfs, and an mvdan.cc/sh shell runs on top of those
// real paths. Closing the session unmounts everything it mounted.
package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/genaforvena/bssh/internal/home"
	"github.com/genaforvena/bssh/internal/join"
	"github.com/genaforvena/bssh/internal/netfile"
	"golang.org/x/term"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// Options control a session.
type Options struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
	// Prompt receives the interactive prompt and the line being edited; nil
	// means Out. It is not Err: a prompt is not an error, and the usage log
	// keeps its first error line from Err.
	Prompt io.Writer
	// Log receives a line per mounted machine; nil discards them. It is not
	// Err: a progress line is not an error, and the usage log's first error
	// line must not become "mounting ...".
	Log io.Writer
	// Skip is a BSSH_SKIP list: the named members are left out of this
	// session as if they were offline, with one line saying so.
	Skip string
	// Command, when set, is a shell program text to run instead of In.
	// JoinedArgs is how many words were joined to make it: a parse error
	// then also says to quote the whole line, since the shell that started
	// bssh already removed the inner quotes.
	Command    string
	JoinedArgs int
	// Script, when set, is a shell program file to run instead of In; Args are
	// its positional parameters ($1, $2, ...).
	Script string
	Args   []string
}

// ExitStatus is the status a shell program ended with. bssh exits with it.
type ExitStatus uint8

// Error makes a non-zero status an error, so callers can tell it from a failure.
func (e ExitStatus) Error() string { return "exit status " + strconv.Itoa(int(e)) }

// ExitCode is the status as a process exit code.
func (e ExitStatus) ExitCode() int { return int(e) }

// mountWait bounds how long a reverse mount may take to appear.
const mountWait = 10 * time.Second

// Run mounts every remote machine, runs the shell until it exits or input
// ends, then unmounts everything it mounted.
func Run(ctx context.Context, n *netfile.Network, opts Options) error {
	if opts.In == nil {
		opts.In = os.Stdin
	}
	if opts.Out == nil {
		opts.Out = os.Stdout
	}
	if opts.Err == nil {
		opts.Err = os.Stderr
	}
	if opts.Prompt == nil {
		opts.Prompt = opts.Out
	}
	// Ctrl-C belongs to the command running, not to bssh: the shell ignores
	// it and keeps going, as an interactive sh does. Otherwise a signal to
	// the whole process group would end the session and orphan the command.
	// The other terminating signals (a service stop, a hangup) are the
	// shell's own: it takes them at a statement boundary, so a trap runs and
	// an untrapped one still ends bssh with 128+n (see interp.PendingSignals).
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, os.Interrupt)
	signal.Notify(signals, interp.ProcessSignals...)
	defer signal.Stop(signals)
	unregister := RegisterSession(n.Name)
	defer unregister()
	s := &session{net: n, opts: opts}
	s.offline = map[string]bool{}
	// Skip first: a skipped member is left out as if it were offline, and
	// applySkip promises "no dial" -- the probe below must not dial it.
	s.applySkip()
	s.reaches = s.reachStates()
	for name, r := range s.reaches {
		if r == offline {
			s.offline[name] = true
		}
	}
	s.applySkip()
	if err := checkJoined(ctx, n, join.SSHRunner, s.offline); err != nil {
		return err
	}
	if err := checkSSHFS(n); err != nil {
		return err
	}
	if err := s.mountAll(); err != nil {
		s.unmountAll()
		return err
	}
	defer s.unmountAll()
	// A bare shell is interactive: with no command and no script nothing will
	// ever touch a member, so the offline ones are named here, once each. A
	// COMMAND or SCRIPT run stays quiet until it touches one (row 9.1: a
	// mistyped path must not be answered with "<member> is offline").
	if s.opts.Command == "" && s.opts.Script == "" {
		s.nameOffline()
	}
	s.signals = signals
	return s.shell(ctx)
}

type session struct {
	net     *netfile.Network
	opts    Options
	lazyMu  sync.Mutex             // guards lazy: paths touch a member from several goroutines
	shared  []*sharedMount         // mounts this session uses (sshfs, NFS and the reverse view), in mount order
	lazy    map[string]*lazyMember // light members mounted on first access (row 10.8)
	offline map[string]bool        // members left out because they could not be reached
	notedMu sync.Mutex             // guards noted: background jobs touch members at once
	noted   map[string]bool        // offline members already named in one line
	said    map[string]bool        // BSSH_SKIP names already reported: Run applies the list twice
	reaches map[string]reach       // what the dial found on each remote member
	signals <-chan os.Signal       // the process signals the shell takes as its own; nil in tests
}

// mountForTest is acquireMount, replaced in tests so a lazy mount is checked
// without a FUSE mount or a holder process.
var mountForTest = acquireMount

// lazyMember is a light member whose mount is taken only when something
// touches /<name> (row 10.8): a session that never touches it costs no mount,
// and one that does mounts it once, however many paths under it are used.
type lazyMember struct {
	m     netfile.Machine
	point string
	once  sync.Once
	sm    *sharedMount
	err   error

	// The member is dialed once, when it is first touched, not at session
	// start: an untouched member costs nothing (row 10.8), and one that does
	// not answer is reported as offline like any other (row 10.10).
	reachOnce sync.Once
	reach     reach
}

// reachState is what dialing the member found out, cached for the session.
// A phone's adb answers or says why at use, so it is not dialed.
func (l *lazyMember) reachState() reach {
	l.reachOnce.Do(func() {
		if l.m.ADB != "" {
			l.reach = reachable
			return
		}
		l.reach = dial(l.m.Host, reachWait)
	})
	return l.reach
}

// acquire takes the member's mount reference, starting the FUSE holder the
// first time; later calls share it.
func (l *lazyMember) acquire(logf func(string, ...any)) (*sharedMount, error) {
	l.once.Do(func() {
		kind, dest := "SSH", l.m.Host
		if l.m.ADB != "" {
			kind, dest = "ADB", l.m.ADB
		}
		logf("mounting %s at %s (light, read-only)", l.m.Name, l.point)
		l.sm, l.err = mountForTest(l.point, []string{"light", l.m.Name, kind, dest})
	})
	return l.sm, l.err
}

// mountLazy mounts the light member at /<name> if something under it is
// touched, and reports the path's error when the mount fails: the mount's own
// reason is in the holder's log, as the session's start would have said.
//
// A member left mounted but not answering -- the holder's commands all stall,
// or /<name> answers EIO -- is a dead mount, not an offline member: its ssh
// answers, so "is offline" would send the user to nothing, while the mount
// fails every read. It says what to do instead, as checkJoined does for a dead
// /<name> at the session's start.
func (s *session) mountLazy(l *lazyMember, path string) error {
	if l.reachState() == offline {
		// Not named here: the caller prints the failing line (row 9.1),
		// so the member is not said twice -- once bare and once as the
		// command's error -- as it was for a light member touched by a
		// command (#434). A path handler wraps this in "open ...:".
		return offlineError{name: l.m.Name}
	}
	if deadMount(l.point) {
		return deadMountError{l.m.Name}
	}
	if err := makeMountPoint(l.point); err != nil {
		return fmt.Errorf("%s: %w", l.point, err)
	}
	if _, err := l.acquire(s.logf); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// makeMountPoint makes point a directory to mount on.
//
// A mount point left behind by an earlier session (a member unmounted only
// lazily, or a holder that died) can still be a mount the kernel holds: a
// stat of it then fails with EIO, and MkdirAll words that as
// `mkdir /router: file exists`, which names neither the mount nor a fix.
// The owner hit exactly that (`cat /router/etc/hostname`, 2026-12-17). A
// path that is there but cannot be read says what it is instead; a real
// directory, or a missing one, is made as before.
func makeMountPoint(point string) error {
	if err := os.MkdirAll(point, 0o755); err == nil { //nolint:gosec // a mount point in /, like any other
		return nil
	} else if !errors.Is(err, fs.ErrExist) {
		return err
	}
	// MkdirAll says "file exists" both for a present directory and for a
	// mount whose stat failed; only the latter is a problem.
	if err := statWithin(point, 5*time.Second); err == nil {
		return nil
	} else if errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return deadMountError{name: strings.TrimPrefix(point, "/")}
}

// deadMountError is a light member mounted at /<name> that cannot be read:
// the mount is there, so it is not offline, and the fix is to unmount it.
type deadMountError struct{ name string }

func (e deadMountError) Error() string {
	return e.name + " is mounted but not answering (a dead mount); unmount it: fusermount3 -uz /" + e.name + ", or restart bssh"
}

// PathReason: cd prints this instead of dash's "can't cd to PATH".
func (e deadMountError) PathReason() error { return e }

// lazyAt mounts the light member holding p, if any: every path handler calls
// it before the path is used, so a mount exists exactly when it is needed.
func (s *session) lazyAt(p string) error {
	if s.lazy == nil {
		return nil
	}
	if !filepath.IsAbs(p) {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		p = filepath.Join(dir, p)
	}
	p = filepath.Clean(p)
	for _, l := range s.lazy {
		if p == l.point || strings.HasPrefix(p, l.point+"/") {
			return s.mountLazy(l, p)
		}
	}
	return nil
}

// reachWait is how long a member gets to answer when something really
// touches it: a light member's first access, or `bssh show` asking whether it
// is up. A member that is up but slow to answer still gets the full wait.
//
// probeWait bounds the dial every session makes at its start, before anything
// is mounted. It is shorter because it is only a probe: a member that does not
// answer is left out of the session, and a member that does answer joins it.
// The whole preflight dials the members at once, so this is the most a start
// pays for a sleeping member, not this per member.
const (
	reachWait = 4 * time.Second
	probeWait = 1 * time.Second
)

func (s *session) logf(format string, args ...any) {
	if s.opts.Log != nil {
		fmt.Fprintf(s.opts.Log, format+"\n", args...)
	}
}

// mountAll mounts every remote machine's whole filesystem at /<name>, and
// gives every remote machine this machine at /<local name>, so a process on a
// remote member sees the driver's files at the same path.
func (s *session) mountAll() error {
	for _, m := range s.net.Machines {
		if m.Local() || s.offline[m.Name] {
			continue
		}
		point := "/" + m.Name
		if m.Light() {
			// A light member has nothing installed and is never joined: its
			// tree is read over ssh shell commands or adb and served here
			// read-only by a FUSE mount (rows 10.2, 10.3). The mount is
			// taken only when something touches /<name> (row 10.8): a
			// session that never touches it costs no mount, and on a router
			// one mount is seconds.
			// Its mount point is made when the mount is taken, so an
			// untouched member also leaves nothing behind.
			if s.lazy == nil {
				s.lazy = map[string]*lazyMember{}
			}
			s.lazy[m.Name] = &lazyMember{m: m, point: point}
			continue
		}
		if err := makeMountPoint(point); err != nil {
			return fmt.Errorf("%s: %w", point, err)
		}
		s.logf("mounting %s:/ at %s", m.Host, point)
		// -f keeps sshfs in the foreground: by default it forks away from
		// bssh, and nothing would then tie the mount's process to the session.
		// Started in the background, it carries the parent-death signal, so a
		// killed bssh takes its mounts' processes with it.
		// A dropped machine must fail a read in bounded time (design rule 7),
		// with or without reconnect: the keepalive gives up after
		// 5 s * 3 = 15 s, well inside a shell's patience. reconnect keeps
		// the mount and retries, so it works again when the machine
		// returns without a repair step.
		//
		// The mount is shared with any other session on this network (row
		// 9.2): a holder owns the sshfs, and this session only references
		// it, so ending this one never unmounts another's view.
		sm, err := acquireMount(point, []string{
			"sshfs",
			m.Host + ":/", point, "-f",
			"-o", "reconnect",
			"-o", "auto_unmount",
			"-o", "ServerAliveInterval=5",
			"-o", "ServerAliveCountMax=3",
			"-o", "ConnectTimeout=10",
		})
		if err != nil {
			return fmt.Errorf("mounting %s at %s: %w", m.Host, point, err)
		}
		s.shared = append(s.shared, sm)
	}
	return s.mountBack()
}

// reach is what dialing a member found out about it.
type reach int

const (
	reachable reach = iota // ssh ran a command there
	refused                // it answers, but will not let this key in
	offline                // it does not answer within reachWait
)

// reachStates dials every remote member at once: a member that is asleep is
// left out of the session instead of holding it up (design: Daily use). A
// member that answers but refuses the key is not offline: it is tried, and its
// login failure says what to run (row 9.3). A member whose address refuses the
// connection at once is likewise tried, and its own error is reported as
// before.
//
// A light member is not dialed here: its mount is taken on first access (row
// 10.8), so a session that never touches it runs nothing on it, not even this
// dial. When it is touched, a member that does not answer is left out like any
// other, instead of failing the whole session (a FUSE mount of a machine that
// does not answer fails at start, row 10.10).
//
// A member left out already (BSSH_SKIP, applied before this dial) is not
// dialed either: a skipped member costs nothing, not even the probe wait.
func (s *session) reachStates() map[string]reach {
	states := map[string]reach{}
	var wg sync.WaitGroup
	var mu sync.Mutex
	for _, m := range s.net.Machines {
		if m.Local() || m.ADB != "" || m.Light() || s.offline[m.Name] {
			continue
		}
		wg.Add(1)
		go func(m netfile.Machine) {
			defer wg.Done()
			r := dial(m.Host, probeWait)
			mu.Lock()
			states[m.Name] = r
			mu.Unlock()
		}(m)
	}
	wg.Wait()
	return states
}

// dial asks ssh whether host answers within wait. It asks ssh itself, so
// an alias, a user@host or a port from the ssh config works exactly as it does
// for the session's own connections. Only a "Permission denied" answer means
// the machine is there but will not let this key in; anything else is offline.
func dial(host string, wait time.Duration) reach {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	// #nosec G204 -- host is the network file's SSH destination.
	cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes",
		"-o", "ConnectTimeout="+strconv.Itoa(int(wait/time.Second)), host, "true")
	cmd.SysProcAttr = childAttr()
	var errOut strings.Builder
	cmd.Stderr = &errOut
	if cmd.Run() == nil {
		return reachable
	}
	if strings.Contains(errOut.String(), "Permission denied") {
		return refused
	}
	return offline
}

// Reachable reports whether host answers an SSH connection within reachWait,
// without opening a session. A member that refuses the key still answers.
func Reachable(host string) bool { return dial(host, reachWait) != offline }

// mountBack gives every remote member this machine at /<local name> over the
// SSH channel bssh already has: ssh runs sshfs -o passive there, and the
// channel's other end is an SFTP server inside bssh serving /. That server
// leaves out this session's own /<machine> mounts: they are this machine's
// mounts of the members, and a member seeing them would see itself through
// us, /beta/alpha/beta/..., which no recursive command could walk to an end
// (acceptance row 4.4).
func (s *session) mountBack() error {
	var local *netfile.Machine
	remote := false
	for i := range s.net.Machines {
		if s.net.Machines[i].Local() {
			local = &s.net.Machines[i]
		} else {
			remote = true
		}
	}
	// A one-machine network has nothing to mount back: no local end is needed.
	if local == nil || !remote {
		return nil
	}
	point := "/" + local.Name
	// The NFS view hides member names, the SFTP view absolute paths under /.
	var hide, hidePaths []string
	for _, m := range s.net.Machines {
		hide = append(hide, m.Name)
		hidePaths = append(hidePaths, "/"+m.Name)
	}
	for _, m := range s.net.Machines {
		if m.Local() || m.Light() || s.offline[m.Name] {
			continue
		}
		darwin, err := isDarwin(m.Host)
		if err != nil {
			return err
		}
		if darwin {
			s.logf("mounting this machine at %s on %s (nfs)", point, m.Name)
			sm, err := acquireMount(point, append([]string{"nfs", m.Host}, hide...))
			if err != nil {
				return fmt.Errorf("%s: %w", m.Host, err)
			}
			s.shared = append(s.shared, sm)
			continue
		}
		// The reverse mount is shared with any other session on this
		// network, as the forward ones are (row 9.2): the holder runs the
		// one ssh and sshfs on the member, serves the SFTP end from inside
		// itself, and the last session out unmounts it. Two sessions each
		// running their own sshfs on the same remote point raced for it,
		// and the loser's start failed with "failed to access mountpoint".
		s.logf("mounting this machine at %s on %s", point, m.Name)
		sm, err := acquireMount(point, append([]string{"back", m.Host}, hidePaths...))
		if err != nil {
			return fmt.Errorf("%s: %w", m.Host, err)
		}
		s.shared = append(s.shared, sm)
	}
	return nil
}

// channel is an io.ReadWriteCloser of the two ends of the SSH channel.
type channel struct {
	r io.ReadCloser
	w io.WriteCloser
}

func (c channel) Read(b []byte) (int, error)  { return c.r.Read(b) }
func (c channel) Write(b []byte) (int, error) { return c.w.Write(b) }
func (c channel) Close() error {
	err := c.w.Close()
	if rerr := c.r.Close(); err == nil {
		err = rerr
	}
	return err
}

// waitMount waits until point is a mount on host, so a process of the session
// does not see an empty directory while sshfs is still connecting. A timeout
// is an error naming the member: a script must not silently see an empty
// /<driver> (design rule 7, bounded failure).
func waitMount(ctx context.Context, host, point string, errBuf *mountErrBuffer) error {
	// #nosec G204 -- host is the network file's SSH destination.
	check := exec.CommandContext(ctx, "ssh", host, "mountpoint", "-q", point)
	deadline := time.Now().Add(mountWait)
	for {
		if err := check.Run(); err == nil {
			return nil
		}
		// The mount program's own reason ends the wait at once: retrying a
		// mount that was refused (no /dev/fuse, no-new-privileges) only
		// spends the whole timeout on a certain failure.
		if reason := errBuf.last(); reason != "" {
			return fmt.Errorf("%s: %s: %s", host, point, reason)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s: %s did not become a mount within %s", host, point, mountWait)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
		check = exec.CommandContext(ctx, "ssh", host, "mountpoint", "-q", point)
	}
}

// unmountAll drops every mount this session uses, in reverse order, reporting
// but not hiding failures. The reverse mount is a shared one like the forward
// mounts: its holder closes the ssh channel and the member's sshfs unmounts
// when the last session drops it.
func (s *session) unmountAll() {
	// A light member's mount was taken on first access (row 10.8) and is
	// closed with the rest: its holder unmounts when this reference drops.
	s.lazyMu.Lock()
	lazy := s.lazy
	s.lazy = nil
	s.lazyMu.Unlock()
	for _, l := range lazy {
		if l.sm != nil {
			if err := l.sm.close(); err != nil {
				fmt.Fprintf(s.opts.Err, "bssh: %v\n", err)
			}
		}
	}
	for i := len(s.shared) - 1; i >= 0; i-- {
		if err := s.shared[i].close(); err != nil {
			fmt.Fprintf(s.opts.Err, "bssh: %v\n", err)
		}
	}
	s.shared = nil
}

// mountErrBuffer passes sshfs's stderr through and keeps its last line, so a
// mount that failed can be reported by its own reason instead of the
// follow-up unmount error.
type mountErrBuffer struct {
	out  io.Writer
	mu   sync.Mutex
	line string
}

func (b *mountErrBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	for _, l := range strings.Split(strings.TrimRight(string(p), "\n"), "\n") {
		if l = strings.TrimSpace(l); l != "" {
			b.line = l
		}
	}
	b.mu.Unlock()
	if b.out != nil {
		return b.out.Write(p)
	}
	return len(p), nil
}

func (b *mountErrBuffer) last() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.line
}

// unmount uses fusermount (3 or 2) and falls back to umount.
func unmount(point string) error {
	var errs []error
	for _, name := range []string{"fusermount3", "fusermount"} {
		if _, err := exec.LookPath(name); err != nil {
			continue
		}
		out, err := exec.Command(name, "-u", point).CombinedOutput()
		if err == nil {
			return nil
		}
		errs = append(errs, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out))))
	}
	out, err := exec.Command("umount", point).CombinedOutput()
	if err == nil {
		return nil
	}
	errs = append(errs, fmt.Errorf("umount: %w: %s", err, strings.TrimSpace(string(out))))
	return errors.Join(errs...)
}

// unmountWait bounds the holder's own unmount: a mount whose machine is gone
// can keep a plain unmount waiting forever, and the holder must not stay stuck
// on a mount nobody is served by.
const unmountWait = 10 * time.Second

// unmountLazyWithin force-unmounts point, waiting at most d. It is lazy (-z):
// a mount whose machine went away is detached at once instead of waiting for
// the server, which may never answer. -z needs fusermount, which owns FUSE
// mounts; umount has no lazy mode, so a mount left in place is reported with
// what is still there and the holder goes on (its stop waits for the mount's
// process, which a detached mount ends).
func unmountLazyWithin(point string, d time.Duration) error {
	bin := ""
	for _, name := range []string{"fusermount3", "fusermount"} {
		if _, err := exec.LookPath(name); err == nil {
			bin = name
			break
		}
	}
	if bin == "" {
		return unmount(point)
	}
	ctx, cancel := context.WithTimeout(context.Background(), d)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "-uz", point).CombinedOutput()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("%s -uz %s: no answer after %s", bin, point, d)
	}
	if err != nil {
		return fmt.Errorf("%s -uz %s: %w: %s", bin, point, err, strings.TrimSpace(string(out)))
	}
	return nil
}

// childAttr is the process attribute of every helper bssh starts: it dies
// with bssh, so a killed session leaves no ssh or sshfs behind.
func childAttr() *syscall.SysProcAttr {
	attr := &syscall.SysProcAttr{}
	dieWithParent(attr)
	return attr
}

// program returns the text to run: the reader holding it, the name it goes by
// in errors, and its text when known so an error can quote it as written. A
// script file or COMMAND line is the text. stdin is not read ahead in
// general: a script may read it. But a non-terminal stdin is itself the
// program, and the shell consumes it to EOF before running anything, so
// `read` gets nothing from it (as under sh); buffering it keeps its text. A
// terminal is read line by line, and its text is not kept.
func (s *session) program() (src io.Reader, name, source string, err error) {
	src, name = s.opts.In, "bssh"
	if s.opts.Script != "" {
		text, err := os.ReadFile(s.opts.Script)
		if err != nil {
			return nil, "", "", err
		}
		src, name, source = strings.NewReader(string(text)), s.opts.Script, string(text)
	}
	if s.opts.Command != "" {
		src, source = strings.NewReader(s.opts.Command), s.opts.Command
	}
	if s.opts.Script == "" && s.opts.Command == "" && !isTerminal(src) {
		text, err := io.ReadAll(src)
		if err != nil {
			return nil, "", "", err
		}
		src, source = strings.NewReader(string(text)), string(text)
	}
	return src, name, source, nil
}

// shell runs input until EOF or `exit`. Non-terminal input is one program: a
// script or a pipe is already whole, and splitting it line by line would run a
// heredoc opener before its body. A terminal is read with the parser's
// interactive mode, which prompts for more input while a statement (including
// an open heredoc) is incomplete and keeps parse errors non-fatal.
func (s *session) shell(ctx context.Context) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	// in is the shell's stdin; src is the program text. A script file is the
	// program, but its stdin stays the caller's: `read` in a script reads
	// what was piped to bssh, as it does under sh.
	in := s.opts.In
	src, name, source, err := s.program()
	if err != nil {
		return err
	}
	params := append([]string{"--"}, s.opts.Args...)
	runnerOpts := []interp.RunnerOption{
		interp.StdIO(in, s.opts.Out, s.opts.Err),
		interp.Dir(dir),
		interp.Params(params...),
		interp.ExecHandlers(s.execHandler),
		interp.Source(source),
		// sh expands an alias defined earlier in a script for the commands
		// after it; only bash's non-POSIX mode gates that on interactivity.
		// bssh is a POSIX shell whether or not a terminal is attached.
		interp.Interactive(true),
	}
	// Non-terminal input is a script: fatal errors (special-builtin
	// errors, expansion errors, failed assignments) exit the shell, as
	// POSIX requires of a non-interactive shell. A terminal is read line
	// by line, and there the same errors only abandon the line.
	terminal := isTerminal(src)
	if !terminal {
		runnerOpts = append(runnerOpts, interp.Script(true))
	}
	runnerOpts = append(runnerOpts, interp.TTY(terminal))
	if s.signals != nil {
		// A signal delivered to bssh from outside is the shell's own, as
		// it is in sh: the one registered channel feeds the shell's
		// statement boundary, so a trap runs and an untrapped one ends
		// the shell.
		runnerOpts = append(runnerOpts, interp.PendingSignals(s.signals))
	}
	runnerOpts = append(runnerOpts, s.offlineHandlers()...)
	// Background jobs belong to the shell, not to the line that started
	// them: a script runs line by line, each line in its own Run, and a
	// later line's `wait` must still see `sleep 1 &` from an earlier one.
	runnerOpts = append(runnerOpts, interp.BackgroundContext(ctx))
	runner, err := interp.New(runnerOpts...)
	if err != nil {
		return err
	}
	parser := syntax.NewParser()
	if !terminal {
		return s.script(ctx, runner, parser, src, name, source)
	}
	// A terminal is edited line by line: the line editor handles the keys,
	// and the parser only sees a finished line. The prompt is bssh's own, so
	// it can show the machine and directory the shell is in.
	// Raw mode: keys reach the editor as typed (no echo, no line buffering),
	// and the editor redraws the line itself.
	restore, err := rawMode(src)
	if err != nil {
		return err
	}
	defer restore()
	// A session ended from outside (SIGTERM, a hangup) must still leave the
	// terminal as it was: a signal death skips the deferred restore. The
	// signal cancels the session; the running command (less on a member,
	// say) is ended with it and waited for, so it cannot paint over the
	// restored terminal on its way out; then bssh exits with the signal's
	// status, as a shell reports it (128+n).
	end := make(chan os.Signal, 1)
	signal.Notify(end, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(end)
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var ending atomic.Bool
	go func() {
		if _, ok := <-end; !ok {
			return
		}
		ending.Store(true)
		stop()
	}()
	// The prompt and the edited line go to Prompt, not Err: Err is where
	// errors go, and the usage log keeps its first error line from there.
	editor := newLineEditor(src, s.opts.Prompt)
	editor.live = true
	editor.prompt = func() string { return s.prompt(runner) }
	editor.complete = func(line string, pos int) (string, []string) {
		return completePath(line, pos, runner.Dir)
	}
	for {
		line, run, quit := editor.read()
		if quit {
			return nil
		}
		if !run {
			continue
		}
		prog, err := parser.Parse(strings.NewReader(line+"\n"), name)
		if err != nil {
			fmt.Fprintf(s.opts.Err, "bssh: %v\n", err)
			continue
		}
		// A command gets the terminal as the user had it: ssh then asks
		// for a remote terminal with those modes (isig, canon, echo),
		// so Ctrl-C and Ctrl-D reach the program there instead of being
		// swallowed by the editor's raw mode. Raw comes back for the
		// next line.
		restore()
		runErr := s.run(ctx, runner, prog, true)
		// A signal (SIGTERM, a hangup) cancelled the session: the command
		// has ended (its ssh died with bssh), so leave now, without
		// re-entering raw mode. The terminal stays restored (deferred),
		// and a line typed behind bssh must be read by the shell after
		// it, not swallowed by the editor.
		if ending.Load() {
			return ExitStatus(128 + int(syscall.SIGTERM))
		}
		restore, err = rawMode(src)
		if err != nil {
			return err
		}
		if runErr != nil {
			return runErr
		}
		if runner.Exited() {
			return nil
		}
	}
}

// script runs a non-terminal program. sh parses and runs it a line at a time,
// not as a whole: a line that is complete when its newline arrives runs
// before a later line fails to parse, so `echo one` prints and then a stray
// `fi` is an error (dash: `one`, then `Syntax error: "fi" unexpected`,
// status 2). Lines stay together while a statement is incomplete, so an `if`
// block or a heredoc runs as one. The last line's status is the shell's (a
// script ending in `false` exits 1).
func (s *session) script(ctx context.Context, runner *interp.Runner, parser *syntax.Parser, src io.Reader, name, source string) error {
	var lastErr error
	lastLineFailed := false
	// The program runs in pieces, one line's statements at a time, but its
	// EXIT trap and exec's files belong to its end: see runner.EndProgram.
	runner.Incremental(true)
	for stmts, err := range parser.InteractiveSeq(src) {
		// A statement still open at the end of the line, or one the parser
		// could not build, waits for the rest: only the complete ones
		// before it run now, as sh runs them.
		stmts = completeStmts(stmts)
		if len(stmts) > 0 {
			prog := &syntax.File{Name: name, Stmts: stmts}
			if runErr := s.run(ctx, runner, prog, false); runErr != nil {
				if runner.Exited() {
					return s.endProgram(ctx, runner, runErr)
				}
				// sh runs the rest of the line after a failed statement
				// (a special builtin's error or a signal to the shell end
				// it, and set Exited); the failure is kept for the line's
				// end.
				lastErr, lastLineFailed = runErr, true
			} else {
				lastLineFailed = false
			}
			if runner.Exited() {
				return s.endProgram(ctx, runner, nil)
			}
		}
		if err == nil {
			continue
		}
		// sh words an error in an arithmetic expansion its own way, naming
		// what the expression lacked and not the line: the expansion is
		// parsed while running, by the interpreter. Give the error the
		// program's name and text first.
		var perr syntax.ParseError
		if errors.As(err, &perr) {
			if perr.Filename == "" {
				// InteractiveSeq builds its file without a name.
				perr.Filename = name
			}
			err = perr
		}
		s.printParseError(err, name, source)
		return s.endProgram(ctx, runner, ExitStatus(2))
	}
	// The status of the last line run is the shell's, as one File's would
	// be: a script ending in `false` exits 1, and one whose last line ends
	// with a failed statement exits with its status (dash exits 2 after
	// `cat <&9` on a bad descriptor).
	if lastErr != nil && !runner.Exited() && lastLineFailed {
		return s.endProgram(ctx, runner, lastErr)
	}
	return s.endProgram(ctx, runner, nil)
}

// endProgram ends a script run line by line: the EXIT trap runs with the
// shell's status, as sh runs it at the script's end, and its own exit (or a
// change of status it makes) is the script's. The parse error's status 2 is
// the trap's `$?` but not the script's own (dash exits 2 with no trap, and a
// trap which keeps 2 leaves it): err is the status the lines left.
func (s *session) endProgram(ctx context.Context, runner *interp.Runner, err error) error {
	var code uint8
	var own ExitStatus
	if errors.As(err, &own) {
		code = uint8(own)
	}
	endErr := runner.EndProgram(ctx, code)
	var status interp.ExitStatus
	switch {
	case endErr == nil:
		return nil
	case errors.As(endErr, &status):
		if status == 0 {
			return nil
		}
		return ExitStatus(status)
	default:
		if ctx.Err() != nil {
			return nil //nolint:nilerr // the cancel is not the user's error; the exit status carries it
		}
		fmt.Fprintf(s.opts.Err, "bssh: %v\n", endErr)
		return err
	}
}

// completeStmts cuts a line's statements at the first one which is not
// complete: a nil statement (the parser's placeholder for what failed), or an
// empty one with no command and no redirection, waiting for the rest of a
// compound command.
func completeStmts(stmts []*syntax.Stmt) []*syntax.Stmt {
	for i, st := range stmts {
		if st == nil || (st.Cmd == nil && len(st.Redirs) == 0) {
			return stmts[:i]
		}
	}
	return stmts
}

// printParseError prints a script parse error and exits 2, as sh and bash
// --posix do. Inside $(( )) dash words the error its own way, quoting the
// expression as written; elsewhere the message says the line and column.
func (s *session) printParseError(err error, name, source string) {
	if msg, ok := arithmParseMessage(err, name, source); ok {
		// A joined COMMAND line still loses the user's quotes: keep the
		// hint that says how to pass it whole.
		if s.opts.JoinedArgs >= 2 {
			msg += fmt.Sprintf("\nquote the whole line: bssh %s 'sh -c \"...\"'", s.net.Name)
		}
		fmt.Fprintln(s.opts.Err, msg)
		return
	}
	// A script (a file or piped stdin) gets dash's prefix: `NAME: LINE: `,
	// with no column, and dash's line for an error it finds at the end of
	// the input (dash reads to the end, so it names one past the last
	// line). A COMMAND line keeps the parser's position, which names the
	// column where the user's own line is.
	if s.opts.Script != "" || (s.opts.Command == "" && name == "bssh") {
		var perr syntax.ParseError
		if errors.As(err, &perr) {
			fmt.Fprintf(s.opts.Err, "%s: %d: %s\n", name, dashErrorLine(perr, source), perr.Text)
			return
		}
	}
	fmt.Fprintf(s.opts.Err, "bssh: %v\n", s.commandParseError(err))
}

// dashErrorLine is the line dash names for a script's parse error. dash
// reads to the end of the input before reporting, so an error it finds
// there (an unclosed construct, a quote, a backquote, a redirect or an
// operator waiting for its word) is named on the line after the last one,
// not on the line the parser gave up on. Measured with dash 0.5.12:
// `a >\n` is `2: ... newline unexpected`, `if true; then\n` is
// `3: ... end of file unexpected`, `a &&\n\n` is `4: ... end of file
// unexpected`, and `a |\n\n;\n` is `3: ... ";" unexpected`.
func dashErrorLine(perr syntax.ParseError, source string) uint {
	lines := strings.Split(source, "\n")
	if atEOF(perr.Text) {
		return uint(len(lines))
	}
	// dash reads the newline that ended the incomplete line as a token,
	// so it names the line after it.
	if perr.Text == "Syntax error: newline unexpected" {
		return perr.Pos.Line() + 1
	}
	// A token after blank lines is named on its own line: the parser's
	// position is already right there.
	if line := int(perr.Pos.Line()); line <= len(lines) && strings.TrimSpace(lines[line-1]) != "" {
		return perr.Pos.Line()
	}
	return uint(len(lines))
}

// atEOF reports a parser message found at the end of the input.
func atEOF(text string) bool {
	return strings.HasPrefix(text, "Syntax error: end of file unexpected") ||
		text == "Syntax error: Unterminated quoted string" ||
		text == "Syntax error: EOF in backquote substitution"
}

// arithmParseMessage words a parse error inside an arithmetic expansion
// ($(( )) or $[ ]) as dash does: `arithmetic expression: expecting
// primary: "1 +"`, with the expression as written, or `Syntax error:
// Missing '))'` when the expansion or a parenthesis in it is not closed.
// name is the shell's name in the prefix (the script's path, or bssh for a
// COMMAND line). ok is false when the error is not inside an arithmetic
// expansion, or its dash wording is not known: the parser's message is
// kept then.
func arithmParseMessage(err error, name, source string) (string, bool) {
	var perr syntax.ParseError
	if !errors.As(err, &perr) || source == "" || perr.Pos.Line() == 0 {
		return "", false
	}
	expr, off, closed, ok := arithmSpan(source, perr.Pos.Offset())
	if !ok {
		return "", false
	}
	// The parser's position can be the whole inner expression rather than
	// the failing token (`(1 !)` reports at the `(`), so the parenthesis
	// depth is taken at the token the message names.
	off = arithmTokenOffset(perr.Text, expr, off)
	word, ok := dashArithmParseWord(perr.Text, expr, off, closed)
	if !ok {
		return "", false
	}
	if unclosedParen(expr, off) && !strings.Contains(expr[off:], ")") {
		// A `(` open at the error with no `)` left to close it: dash gives
		// up with "Missing '))'".
		return fmt.Sprintf("%s: %d: Syntax error: Missing '))'", name, arithmMissingLine(source)), true
	}
	if word == missingArithmEnd {
		return fmt.Sprintf("%s: %d: Syntax error: Missing '))'", name, arithmMissingLine(source)), true
	}
	// dash puts the expression between double quotes as written, with
	// no escaping of its own quotes or backslashes (`" x["1"] "`).
	return fmt.Sprintf("%s: %d: arithmetic expression: %s: \"%s\"", name, perr.Pos.Line(), word, expr), true
}

// arithmMissingLine is the line dash names for "Syntax error: Missing '))'":
// it reads to the end of the input, so it reports one past the last line
// (a final line without a newline counts as a line). bssh's parser reports
// the line the expansion is on.
func arithmMissingLine(source string) int {
	return strings.Count(source, "\n") + 1
}

// arithmTokenOffset moves off forward to the token a parser message names
// ("reached `!` without matching..."), when the token appears later in the
// expression: the position of that message is the start of the construct it
// was parsing, not the token. The token is in backquotes, except for a
// LitWord, found by its first character. off is kept when it is not found.
func arithmTokenOffset(msg, expr string, off int) int {
	tok := ""
	if i := strings.IndexByte(msg, '`'); i >= 0 {
		if j := strings.IndexByte(msg[i+1:], '`'); j >= 0 {
			tok = msg[i+1 : i+1+j]
		}
	} else if strings.Contains(msg, "LitWord") {
		tok = ""
	} else {
		return off
	}
	for k := off; k < len(expr); k++ {
		if tok == "" {
			if c := expr[k]; c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' {
				return k
			}
			continue
		}
		if strings.HasPrefix(expr[k:], tok) {
			return k
		}
	}
	return off
}

// missingArithmEnd is what dash says when an arithmetic expansion or a
// parenthesis in it is not closed.
const missingArithmEnd = "Missing '))'"

// arithmSpan finds the arithmetic expansion around off: the expression's
// text between $(( and )) (or $[ and ]), the offset inside it, and whether
// its closing token is there. The innermost expansion wins.
func arithmSpan(source string, off uint) (expr string, offInExpr int, closed, ok bool) {
	pos := int(off)
	start, end := -1, -1
	for i := 0; i+2 < len(source); i++ {
		var s int
		switch {
		case source[i] == '$' && source[i+1] == '(' && source[i+2] == '(':
			s = i + 3
		case source[i] == '$' && source[i+1] == '[':
			s = i + 2
		default:
			continue
		}
		if s-3 > pos || s <= start {
			continue
		}
		start = s
		closer := "))"
		if source[i+1] == '[' {
			closer = "]"
		}
		end = arithmClose(source, start, closer)
	}
	if start < 0 {
		return "", 0, false, false
	}
	closed = end >= 0
	if !closed {
		end = len(source)
	}
	closer := 2
	if start >= 2 && source[start-2] == '$' && source[start-1] == '[' {
		closer = 1
	}
	// The error may be on the opening token ($(( itself, for a mismatch)
	// or on the closing one, as well as inside the expression. dash reads
	// the whole expression before it reports, so an error at either end
	// is about the same text.
	if pos < start-3 || pos > end+closer {
		return "", 0, false, false
	}
	pos = max(start, min(pos, end))
	return source[start:end], pos - start, closed, true
}

// arithmClose finds the closing token of the expansion whose expression
// starts at start, skipping parentheses nested inside it. It is -1 if the
// expansion never closes.
func arithmClose(source string, start int, closer string) int {
	depth := 0
	for k := start; k < len(source); k++ {
		switch source[k] {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
				continue
			}
		}
		if strings.HasPrefix(source[k:], closer) {
			return k
		}
	}
	return -1
}

// unclosedParen reports whether a `(` is open at off in expr. dash gives up
// on an expression with an unclosed parenthesis ("Missing '))'"), so its
// word for a later error is not known from one measurement.
func unclosedParen(expr string, off int) bool {
	return parenDepth(expr, off) > 0
}

// parenDepth counts the parentheses open at off in expr.
func parenDepth(expr string, off int) int {
	depth := 0
	for _, r := range expr[:off] {
		switch r {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		}
	}
	return depth
}

// dashArithmParseWord words one arithmetic parse error as dash does, from
// the parser's own message. dash's parser is a yacc grammar, so its word
// names the token it wanted at that point: a value it has just read makes
// it expect an operator ("expecting EOF"), a token that can start no
// primary makes it expect one ("expecting primary"), and inside
// parentheses it expects "')'" where it would expect EOF outside.
func dashArithmParseWord(msg, expr string, off int, closed bool) (string, bool) {
	parens := parenDepth(expr, off)
	switch {
	case !closed:
		// sh reads the whole expression first: nothing closed it.
		return missingArithmEnd, true
	case strings.Contains(msg, "reached `)` without matching `[` with `]`"):
		// A `)` closing a bracket that was never closed (`$(( (a[1) ))`):
		// dash has read the subscript as a value and, inside a
		// parenthesis, wants its own `)`.
		if parens > 0 {
			return "expecting ')'", true
		}
		return "expecting EOF", true
	case strings.Contains(msg, "reached `)` without matching"):
		// A `)` the parser did not expect: dash had read a value there
		// and wanted an operator.
		return "expecting EOF", true
	case strings.Contains(msg, "reached LitWord without matching"), strings.Contains(msg, "reached `#` without matching"),
		strings.Contains(msg, "without matching `(` with `)`"):
		return arithmJunkWord(expr, off, parens), true
	case strings.Contains(msg, "not a valid arithmetic operator"):
		// A token that is no operator where dash had a value: it wants the
		// next operator, or the `)` at the level a comma or subscript left
		// (`$(( (1 , 2) @ ))` is `)` even though the `(` is closed).
		fallback := "expecting EOF"
		if parens > 0 {
			fallback = "expecting ')'"
		}
		return valueLevelWord(expr, off, fallback), true
	case strings.Contains(msg, "ternary operator missing `?` before"):
		// A comma or subscript read a value: dash's est() is at that
		// level and it wants an operator or the `)` there, whatever
		// parenthesis was opened since (`$(( 1 , ( : ) ))` is EOF,
		// `$(( (1 , : ) ))` is `)`).
		if depth, ok := valueDepth(expr, off); ok {
			if depth > 0 {
				return "expecting ')'", true
			}
			return "expecting EOF", true
		}
		if strings.TrimSpace(expr[:off]) == "" || afterBareParen(expr, off) {
			return "expecting primary", true
		}
		if parens > 0 {
			return "expecting ')'", true
		}
		return "expecting EOF", true
	case strings.Contains(msg, "ternary operator missing `:` after"):
		// `1 ? 2` with no `:`: dash wants the `:`, in parentheses too,
		// unless a comma or subscript read a value: its est() is then at
		// that level and wants an operator or the `)`
		// (`$(( x[1] ? 2 ))` is EOF, `$(( (x[1] ? 2)) ))` is `)`).
		return valueLevelWord(expr, off, "expecting ':'"), true
	case strings.Contains(msg, "must be followed by an expression"), strings.Contains(msg, "must follow an expression"):
		return arithmWantedAfterMissingValue(msg, expr, off), true
	case strings.Contains(msg, "must follow a name"):
		if strings.Contains(msg, "`[`") {
			// A `[` with no name before it: dash wants a primary unless a
			// comma or subscript already read a value, and then it is
			// where that value left est().
			return wantedAfterValue(expr, off), true
		}
		return arithmWantedAfterName(msg, expr, off, parens), true
	case strings.Contains(msg, "must be followed by a literal"):
		// `++` or `--` with no name after it: dash wants a primary, unless
		// a comma or subscript already read a value (`$(( 1 , ++ ))`).
		return wantedAfterValue(expr, off), true
	}
	return "", false
}

// arithmWantedAfterMissingValue words a parser error about a missing value.
// A `[` with no name before it starts no subscript, so dash wants a primary
// (`$(( 1 + [ ))`); a comma still leaves it waiting for its `)` inside a
// parenthesis (`$(( (1 ,) ))`); anything else wants the primary first
// (`$(( (1 +) ))`). A comma or subscript already read as a value keeps
// dash where that value left it (`$(( 1 , ))` is EOF, `$(( (1 , @) ))` is
// `)`) even when the failing token opens a parenthesis.
func arithmWantedAfterMissingValue(msg, expr string, off int) string {
	if strings.Contains(msg, "`[`") {
		return wantedAfterValue(expr, off)
	}
	if depth, ok := valueDepth(expr, off); ok {
		if depth > 0 {
			return "expecting ')'"
		}
		return "expecting EOF"
	}
	return arithmWantedAfterOperator(msg, parenDepthWithin(expr, off))
}

// wantedAfterValue words the error at off for a token that starts no value,
// when a comma or a subscript before it may already have read one. dash's
// grammar has no comma operator and reads `a[...]` as one token, so est()
// is then at that value's parenthesis depth and wants the next operator, or
// the `)` that closes the value's parenthesis. fallback is dash's word when
// no value was read.
func wantedAfterValue(expr string, off int) string {
	return valueLevelWord(expr, off, "expecting primary")
}

// valueLevelWord is dash's word at the parenthesis level est() is at after
// a comma or subscript read a value: the `)` of the parenthesis that level
// sits in, or the next operator at top level. fallback is the word when no
// value was read.
func valueLevelWord(expr string, off int, fallback string) string {
	depth, ok := valueDepth(expr, off)
	if !ok {
		return fallback
	}
	if depth > 0 {
		return "expecting ')'"
	}
	return "expecting EOF"
}

// valueDepth is the parenthesis depth dash's est() is at after it read a
// value: the depth at the first comma or name-subscript at or before off in
// expr, since dash's grammar reads a comma there as the end of a value and
// never returns to the enclosing level. ok is false when there is none.
// Measured with dash 0.5.12: `$(( (1 , @) ))` and `$(( (x[1] + [) ))` are
// `expecting ')'`, `$(( 1 , (2 +) ))` is `expecting EOF`.
func valueDepth(expr string, off int) (depth int, ok bool) {
	before := expr[:min(off+1, len(expr))]
	k := valueComma(before)
	if k >= 0 {
		depth, ok = parenDepth(before, k), true
	}
	if j := firstSubscriptName(before); j >= 0 && (k < 0 || j < k) {
		depth, ok = parenDepth(before, j), true
	}
	return depth, ok
}

// valueComma is the position of the first comma in before that ends a
// value, or -1: dash's grammar has no comma operator, so a comma after a
// value is where est() stops, while one with no value before it (`$(( , 1 ))`
// or `$(( 1 + , ))`) leaves it expecting a primary.
func valueComma(before string) int {
	for k := range len(before) {
		if before[k] != ',' {
			continue
		}
		j := k - 1
		for j >= 0 && (before[j] == ' ' || before[j] == '\t') {
			j--
		}
		if j < 0 {
			return -1
		}
		c := before[j]
		if c == ']' || c == ')' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return k
		}
	}
	return -1
}

// firstSubscriptName is the position of the first `[` at or before the end
// of before that follows a name, or -1. dash reads `a[...]` as one token; a
// `[` after an operator or with nothing before it starts no subscript.
func firstSubscriptName(before string) int {
	for k := range len(before) {
		if before[k] != '[' {
			continue
		}
		j := k - 1
		for j >= 0 && (before[j] == ' ' || before[j] == '\t') {
			j--
		}
		if j < 0 {
			continue
		}
		c := before[j]
		if c == ']' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return k
		}
	}
	return -1
}

// parenDepthWithin is parenDepth counting a `(` at off itself.
func parenDepthWithin(expr string, off int) int {
	if off < len(expr) && expr[off] == '(' {
		return parenDepth(expr, off+1)
	}
	return parenDepth(expr, off)
}

// arithmWantedAfterOperator is dash's word for an operator with no value
// after it. Inside a parenthesis dash's grammar is waiting for its `)` where
// the token is a comma (`$(( (1,) ))`) and words the error against it; for a
// plain operator it wants the primary first (`$(( (1 +) ))`).
func arithmWantedAfterOperator(msg string, parens int) string {
	if parens > 0 && strings.Contains(msg, "`,`") {
		return "expecting ')'"
	}
	return "expecting primary"
}

// arithmWantedAfterName is dash's word for an assignment operator after
// something it cannot assign to. `++` and `--` there leave it expecting a
// primary. After a value it wants the `)` inside parentheses
// (`$(( (1 =) ))`) and the next operator outside ("expecting EOF"); with no
// value before the operator (`$(( (=) ))`) it wants a primary.
func arithmWantedAfterName(msg, expr string, off, parens int) string {
	if strings.Contains(msg, "`++`") || strings.Contains(msg, "`--`") {
		// A value read by a comma or subscript comes first: dash then
		// wants an operator, not a primary (`$(( x[1] ++ ))` is EOF).
		return wantedAfterValue(expr, off)
	}
	// A comma or subscript read a value first: dash's est() is at that
	// level and words the error there even right after a bare `(`
	// (`$(( 1 , ( = ) ))` is EOF, `$(( (1 , = ) ))` is `)`), while
	// without one a bare `(` still wants a primary.
	before := strings.TrimRight(expr[:off], " \t")
	if depth, ok := valueDepth(expr, off); ok {
		if depth > 0 {
			return "expecting ')'"
		}
		return "expecting EOF"
	}
	if before == "" || before[len(before)-1] == '(' {
		return "expecting primary"
	}
	if parens > 0 {
		return "expecting ')'"
	}
	return "expecting EOF"
}

// afterBareParen reports whether only blanks stand between the last open
// parenthesis before off and off: dash has read no primary there, so it
// wants one rather than the `)`.
func afterBareParen(expr string, off int) bool {
	before := strings.TrimRight(expr[:off], " \t")
	k := strings.LastIndexByte(before, '(')
	return k >= 0 && strings.TrimSpace(before[k+1:]) == ""
}

// arithmJunkWord is dash's word for junk where it had read a value:
// inside a parenthesis its grammar waits for the `)` (`$(( (1 : 2) ))`),
// outside for an operator. A token that can start no primary is different:
// with no value read yet in that parenthesis dash wants one
// (`$(( ( @ 1 ) ))`). A comma or subscript read earlier decides the level
// dash's est() is at, even past a `(` opened afterwards (`$(( 1 , (@) ))`
// is `expecting EOF`). The error may name the `(` itself, which is open.
func arithmJunkWord(expr string, off, parens int) string {
	if depth, ok := valueDepth(expr, off); ok {
		if depth > 0 {
			return "expecting ')'"
		}
		return "expecting EOF"
	}
	if off < len(expr) && expr[off] == '(' {
		parens++
	}
	if parens == 0 {
		return "expecting EOF"
	}
	if !arithmStartsPrimary(expr, arithmOpenParen(expr, off)+1) {
		return "expecting primary"
	}
	return "expecting ')'"
}

// arithmOpenParen is the position of the innermost `(` open at off in expr,
// counting a `(` at off itself, or -1 when none is.
func arithmOpenParen(expr string, off int) int {
	if off < len(expr) && expr[off] == '(' {
		return off
	}
	return strings.LastIndexByte(expr[:off], '(')
}

// arithmStartsPrimary reports whether the first token at or after off in
// expr is one dash can begin a primary with: a number, a name, or another
// `(`. A token like `@` or `#` begins none, so dash wants a primary rather
// than the `)` that would follow a value.
func arithmStartsPrimary(expr string, off int) bool {
	for k := off; k < len(expr); k++ {
		c := expr[k]
		switch {
		case c == ' ' || c == '\t':
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_', c == '(':
			return true
		default:
			return false
		}
	}
	return false
}

// commandParseError is a parse error in a COMMAND line. When the line was
// several words joined by bssh (bssh home sh -c "..." without quoting the
// whole line), the outer shell already removed the quotes, so the error is
// about the joined text, not what the user wrote: say how to keep it whole.
func (s *session) commandParseError(err error) error {
	var perr syntax.ParseError
	if !errors.As(err, &perr) || s.opts.JoinedArgs < 2 {
		return err
	}
	return fmt.Errorf("%w\nquote the whole line: bssh %s 'sh -c \"...\"'", err, s.net.Name)
}

// prompt is the interactive prompt: the machine and directory the shell is
// in, as a person sees them. It is computed from the runner's directory
// because `cd` inside the shell changes it.
func (s *session) prompt(runner *interp.Runner) string {
	dir := runner.Dir
	m := s.currentMachine(dir)
	homeDir, _ := home.Dir()
	if homeDir != "" && strings.HasPrefix(dir, homeDir) {
		dir = "~" + strings.TrimPrefix(dir, homeDir)
	}
	if m.name == "" {
		return fmt.Sprintf("%s $ ", dir)
	}
	return fmt.Sprintf("%s:%s $ ", m.name, dir)
}

// run executes one parsed program. A non-zero end status is returned so bssh
// exits with it; an interactive shell only ends when the program said `exit`.
func (s *session) run(ctx context.Context, runner *interp.Runner, prog *syntax.File, interactive bool) error {
	runErr := runner.Run(ctx, prog)
	if runErr == nil {
		return nil
	}
	var status interp.ExitStatus
	if errors.As(runErr, &status) {
		if interactive && !runner.Exited() {
			return nil
		}
		if status == 0 {
			return nil
		}
		return ExitStatus(status)
	}
	// A cancelled session (SIGTERM, a hangup) ends the command through its
	// ctx, and the command's error is then the ctx's own reason: "context
	// canceled" is a Go detail, and the caller already knows it ended the
	// run. The exit status says what happened; it is not printed as a
	// bssh error.
	if ctx.Err() != nil {
		return nil //nolint:nilerr // the cancel is not the user's error; the exit status carries it
	}
	fmt.Fprintf(s.opts.Err, "bssh: %v\n", runErr)
	return nil
}

// isTerminalWriter reports whether w is a terminal, like isTerminal.
func isTerminalWriter(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// isTerminal reports whether r is a terminal. A character device is not
// enough: /dev/null is one too, so a session fed </dev/null would be taken for
// an interactive one and rawMode would fail on it with ENOTTY.
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// rawMode puts a terminal into raw mode and returns the function that puts it
// back. A source that is not a terminal needs no change.
func rawMode(src io.Reader) (func(), error) {
	f, ok := src.(*os.File)
	if !ok || !isTerminal(src) {
		return func() {}, nil
	}
	state, err := term.MakeRaw(int(f.Fd()))
	if err != nil {
		return nil, err
	}
	return func() { _ = term.Restore(int(f.Fd()), state) }, nil
}
