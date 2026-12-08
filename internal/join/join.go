// Package join sets a machine up as a member of a bssh network.
//
// Each member gets a directory /<name> for every machine of the network, so
// scripts and programs see ordinary paths. Creating entries in / needs admin
// rights, asked for once per member; listing / does not. Every member is
// checked first, so a name taken by something else stops the join before
// anything is created; names an earlier join made are left as they are.
package join

import (
	"bytes"
	"context"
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
// /. It does what is missing, so a join that stopped half way is finished by running it again.
func Join(ctx context.Context, n *netfile.Network, opts Options) error {
	logf := func(string, ...any) {}
	if opts.Log != nil {
		logf = func(format string, args ...any) { fmt.Fprintf(opts.Log, format+"\n", args...) }
	}
	runners := make([]Runner, len(n.Machines))
	for i, m := range n.Machines {
		runners[i] = SSHRunner(m)
	}

	// Preflight: on every member each name is either free or already set up by an earlier join.
	// Anything else stops the join before anything is created.
	missing := make([][]netfile.Machine, len(n.Machines))
	for i, m := range n.Machines {
		// The check goes on stdin: sshd rejoins the remote argv with spaces, so `sh -c`
		// arguments would be mangled. Names are validated, so interpolating is safe.
		out, err := runners[i](ctx, stateScript("", m.Name, names(n)), "sh")
		if err != nil {
			return fmt.Errorf("checking %s: %w", m.Name, err)
		}
		states := strings.Fields(out)
		if len(states) != len(n.Machines) {
			return fmt.Errorf("checking %s: unexpected answer %q", m.Name, out)
		}
		for j, other := range n.Machines {
			switch states[j] {
			case "done":
			case "free":
				missing[i] = append(missing[i], other)
			default:
				return fmt.Errorf("%s: /%s already exists on %s; remove it or pick another name",
					n.Name, other.Name, m.Name)
			}
		}
	}

	// One privileged command per member creates all its missing names at once.
	for i, m := range n.Machines {
		if len(missing[i]) == 0 {
			logf("%s: already joined", m.Name)
			continue
		}
		in := "umask 022\n"
		mctx := ctx
		var created []string
		for _, other := range missing[i] {
			created = append(created, "/"+other.Name)
			if other.Name == m.Name {
				// Own name: a link to /, so programs that resolve it see /.
				in += "ln -s -- / /" + other.Name + "\n"
				continue
			}
			// A mount point for the session: sshfs mounts over it, so it
			// must belong to the user who will run the session there.
			in += "mkdir -p -- /" + other.Name + "\n"
			if opts.UseSudo {
				// sudo makes the script run as root; the mount point
				// belongs to the user who invoked sudo.
				in += "chown -- \"${SUDO_USER:-root}\" /" + other.Name + "\n"
			}
		}
		logf("%s: creating %s", m.Name, strings.Join(created, " "))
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
			return fmt.Errorf("creating directories on %s (run bssh join again to finish): %w", m.Name, err)
		}
	}
	return nil
}

// stateScript prints one word per name for a member called own: free (nothing there), done (what
// an earlier join made: the link to / for its own name, else an empty directory of the connecting
// user) or taken. root is "" outside tests.
func stateScript(root, own string, all []string) string {
	script := ""
	for _, name := range all {
		p := root + "/" + name
		done := "[ -d " + p + " ] && [ ! -L " + p + " ] && [ -O " + p + " ] && [ -z \"$(ls -A " + p + ")\" ]"
		if name == own {
			done = "[ -L " + p + " ] && [ \"$(readlink " + p + ")\" = / ]"
		}
		script += "if [ ! -e " + p + " ] && [ ! -L " + p + " ]; then echo free; elif " + done +
			"; then echo done; else echo taken; fi\n"
	}
	return script
}

func names(n *netfile.Network) []string {
	out := make([]string, len(n.Machines))
	for i, m := range n.Machines {
		out[i] = m.Name
	}
	return out
}
