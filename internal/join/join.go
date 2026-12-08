// Package join sets a machine up as a member of a bssh network.
//
// Each member gets a directory /<name> for every machine of the network, so
// scripts and programs see ordinary paths. Creating entries in / needs admin
// rights, asked for once per member; listing / does not. Every member is
// checked first, so a name that already exists anywhere stops the join before
// anything is created.
package join

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/genaforvena/bssh/internal/netfile"
)

// Runner runs one program with args, stdin from in, and returns its stdout.
// The ssh Runner reads stdin to the remote command and returns its stdout, so
// same-machine and remote commands share one code path.
type Runner func(ctx context.Context, in string, name string, args ...string) (stdout string, err error)

// SSHRunner runs commands on a machine over the system ssh, as the account in
// the network file. Local runs them directly.
//
// A command that may ask the user something (sudo's password prompt) gets a
// terminal: with tty, ssh allocates one (-t), so the question reaches the
// user's terminal and the typed answer comes back from it. Stdin still carries
// the script, so sudo must read the answer from the terminal, not from stdin.
// Without tty, stdout and stderr stay separate and nothing is echoed.
func SSHRunner(m netfile.Machine) Runner {
	return func(ctx context.Context, in string, name string, args ...string) (string, error) {
		var cmd *exec.Cmd
		if m.Local() {
			cmd = exec.CommandContext(ctx, name, args...)
		} else {
			remote := append([]string{m.Host, name}, args...)
			if ctx.Value(ttyKey{}) != nil {
				// -t: a terminal on the remote side, so a prompt (sudo's
				// password) is shown and the answer typed; stdin still
				// carries the script.
				remote = append([]string{"-t"}, remote...)
			}
			cmd = exec.CommandContext(ctx, "ssh", remote...)
		}
		cmd.Stdin = strings.NewReader(in)
		var out, errOut bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errOut
		err := cmd.Run()
		if err != nil {
			return out.String(), fmt.Errorf("%s: %s: %w", m.Name, strings.TrimSpace(errOut.String()), err)
		}
		return out.String(), nil
	}
}

// TTYSession belongs to ctx: the commands run under it get a terminal.
type ttyKey struct{}

// WithTTY marks ctx so that SSHRunner allocates a terminal for its commands.
func WithTTY(ctx context.Context) context.Context {
	return context.WithValue(ctx, ttyKey{}, true)
}

// Options control what Join does.
type Options struct {
	// UseSudo runs the privileged command through sudo on a terminal, so a
	// password prompt can be answered; without it the command must already
	// have the rights (for example as root).
	UseSudo bool
	// Log receives a progress line per member; nil discards them.
	Log io.Writer
}

// Join creates /<name> for every machine of n on every machine of n. A
// machine's own name is a symlink to /, so /alpha on alpha is the same tree as
// /. It refuses, creating nothing, if any member already has one of those names.
func Join(ctx context.Context, n *netfile.Network, opts Options) error {
	logf := func(string, ...any) {}
	if opts.Log != nil {
		logf = func(format string, args ...any) { fmt.Fprintf(opts.Log, format+"\n", args...) }
	}
	runners := make([]Runner, len(n.Machines))
	for i, m := range n.Machines {
		runners[i] = SSHRunner(m)
	}

	// Preflight: every name must be free on every member.
	for i, m := range n.Machines {
		for _, other := range n.Machines {
			// The check goes on stdin: sshd rejoins the remote argv with
			// spaces, so `sh -c` arguments would be mangled. Names are
			// validated, so interpolating is safe.
			_, err := runners[i](ctx, "test -e /"+other.Name+" || test -L /"+other.Name+"\n", "sh")
			var exit *exec.ExitError
			switch {
			case err == nil:
				return fmt.Errorf("%s: /%s already exists on %s; remove it or pick another name",
					n.Name, other.Name, m.Name)
			case errors.As(err, &exit) && exit.ExitCode() == 1:
				// test: absent, as wanted.
			default:
				return fmt.Errorf("checking /%s on %s: %w", other.Name, m.Name, err)
			}
		}
	}

	// One privileged command per member creates all the names at once.
	for i, m := range n.Machines {
		logf("%s: creating %s", m.Name, strings.Join(dirNames(n), " "))
		in := "umask 022\n"
		mctx := ctx
		for _, other := range n.Machines {
			switch other.Name {
			case m.Name:
				// Own name: a link to /, so programs that resolve it see /.
				in += "ln -s -- / /" + other.Name + "\n"
			default:
				// A mount point for the session: sshfs mounts over it, so it
				// must belong to the user who will run the session there.
				in += "mkdir -p -- /" + other.Name + "\n"
				if opts.UseSudo {
					// sudo makes the script run as root; the mount point
					// belongs to the user who invoked sudo.
					in += "chown -- \"${SUDO_USER:-root}\" /" + other.Name + "\n"
				}
			}
		}
		// The script goes on stdin, not as an argument: sshd rejoins the
		// remote argv with spaces, so a multi-line argument reaches sh -c
		// mangled.
		args := []string{"sh", "-s"}
		if opts.UseSudo {
			// sudo asks on the terminal, once per machine.
			mctx = WithTTY(mctx)
			args = append([]string{"sudo"}, args...)
		}
		if _, err := runners[i](mctx, in, args[0], args[1:]...); err != nil {
			return fmt.Errorf("creating directories on %s: %w", m.Name, err)
		}
	}
	return nil
}

func dirNames(n *netfile.Network) []string {
	names := make([]string, len(n.Machines))
	for i, m := range n.Machines {
		names[i] = "/" + m.Name
	}
	return names
}
