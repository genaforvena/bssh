// Package session opens a bssh shell: every remote machine of the network is
// mounted at /<name> with sshfs, and an mvdan.cc/sh shell runs on top of those
// real paths. Closing the session unmounts everything it mounted.
package session

import (
	"bufio"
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
}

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
		if err := os.MkdirAll(point, 0o755); err != nil {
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
		if out, err := exec.Command(name, "-u", point).CombinedOutput(); err == nil {
			return nil
		} else {
			errs = append(errs, fmt.Errorf("%s: %v: %s", name, err, strings.TrimSpace(string(out))))
		}
	}
	if out, err := exec.Command("umount", point).CombinedOutput(); err == nil {
		return nil
	} else {
		errs = append(errs, fmt.Errorf("umount: %v: %s", err, strings.TrimSpace(string(out))))
	}
	return errors.Join(errs...)
}

// shell reads commands until EOF or `exit`, keeping parse errors non-fatal and
// continuing an incomplete command on the next line.
func (s *session) shell(ctx context.Context) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	runner, err := interp.New(interp.StdIO(s.opts.In, s.opts.Out, s.opts.Err), interp.Dir(dir))
	if err != nil {
		return err
	}
	parser := syntax.NewParser()
	reader := bufio.NewReader(s.opts.In)
	tty := isTerminal(s.opts.In)
	var buf strings.Builder
	for {
		if tty {
			if buf.Len() == 0 {
				fmt.Fprint(s.opts.Err, "$ ")
			} else {
				fmt.Fprint(s.opts.Err, "> ")
			}
		}
		line, readErr := reader.ReadString('\n')
		buf.WriteString(line)
		if readErr != nil && readErr != io.EOF {
			return readErr
		}
		atEOF := readErr == io.EOF
		if !atEOF || strings.TrimSpace(buf.String()) != "" {
			prog, parseErr := parser.Parse(strings.NewReader(buf.String()), "bssh")
			if parseErr != nil && !syntax.IsIncomplete(parseErr) {
				fmt.Fprintf(s.opts.Err, "bssh: %v\n", parseErr)
				buf.Reset()
				continue
			}
			if parseErr == nil {
				buf.Reset()
				if runErr := runner.Run(ctx, prog); runErr != nil {
					var status interp.ExitStatus
					if errors.As(runErr, &status) {
						if status == 0 {
							continue
						}
						return fmt.Errorf("exit status %s", strconv.Itoa(int(status)))
					}
					fmt.Fprintf(s.opts.Err, "bssh: %v\n", runErr)
				}
			}
		}
		if atEOF {
			return nil
		}
	}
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
