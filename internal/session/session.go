// Package session opens a bssh shell: every remote machine of the network is
// mounted at /<name> with sshfs, and an mvdan.cc/sh shell runs on top of those
// real paths. Closing the session unmounts everything it mounted.
package session

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/genaforvena/bssh/internal/netfile"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"
)

// Options control a session.
type Options struct {
	In  io.Reader
	Out io.Writer
	Err io.Writer
	// Log receives a line per mounted machine; nil discards them.
	Log io.Writer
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
	s := &session{net: n, opts: opts}
	if err := s.mountAll(); err != nil {
		s.unmountAll()
		return err
	}
	defer s.unmountAll()
	return s.shell(ctx)
}

type session struct {
	net     *netfile.Network
	opts    Options
	mounted []string // mountpoints, in mount order
}

func (s *session) logf(format string, args ...any) {
	if s.opts.Log != nil {
		fmt.Fprintf(s.opts.Log, format+"\n", args...)
	}
}

// mountAll mounts every remote machine's whole filesystem at /<name>.
func (s *session) mountAll() error {
	for _, m := range s.net.Machines {
		if m.Local() {
			continue
		}
		point := "/" + m.Name
		if err := os.MkdirAll(point, 0o755); err != nil { //nolint:gosec // a mount point in /, like any other
			return fmt.Errorf("%s: %w", point, err)
		}
		s.logf("mounting %s:/ at %s", m.Host, point)
		cmd := exec.Command("sshfs", m.Host+":/", point,
			"-o", "reconnect",
			"-o", "ServerAliveInterval=15",
			"-o", "ServerAliveCountMax=3",
			"-o", "ConnectTimeout=10")
		cmd.Stderr = s.opts.Err
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("mounting %s at %s: %w", m.Host, point, err)
		}
		s.mounted = append(s.mounted, point)
	}
	return nil
}

// unmountAll unmounts in reverse order, reporting but not hiding failures.
func (s *session) unmountAll() {
	for i := len(s.mounted) - 1; i >= 0; i-- {
		point := s.mounted[i]
		if err := unmount(point); err != nil {
			fmt.Fprintf(s.opts.Err, "bssh: unmounting %s: %v\n", point, err)
		}
	}
	s.mounted = nil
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
	src := in
	name := "bssh"
	if s.opts.Script != "" {
		f, err := os.Open(s.opts.Script)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		src = f
		name = s.opts.Script
	}
	params := append([]string{"--"}, s.opts.Args...)
	runner, err := interp.New(
		interp.StdIO(in, s.opts.Out, s.opts.Err),
		interp.Dir(dir),
		interp.Params(params...),
	)
	if err != nil {
		return err
	}
	parser := syntax.NewParser()
	if !isTerminal(src) {
		prog, err := parser.Parse(src, name)
		if err != nil {
			return err
		}
		return s.run(ctx, runner, prog, false)
	}
	for stmts, err := range parser.InteractiveSeq(src) {
		if err != nil {
			fmt.Fprintf(s.opts.Err, "bssh: %v\n", err)
			continue
		}
		if parser.Incomplete() {
			fmt.Fprint(s.opts.Err, "> ")
			continue
		}
		prog := &syntax.File{Stmts: stmts}
		if err := s.run(ctx, runner, prog, true); err != nil {
			return err
		}
		fmt.Fprint(s.opts.Err, "$ ")
	}
	return nil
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
	fmt.Fprintf(s.opts.Err, "bssh: %v\n", runErr)
	return nil
}

// isTerminal reports whether r is a terminal (a character device).
func isTerminal(r io.Reader) bool {
	f, ok := r.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
