// Package join sets a machine up as a member of a bssh network.
//
// Each member gets a directory /<name> for every machine of the network, so
// scripts and programs see ordinary paths. Creating entries in / needs admin
// rights, asked for once per member; listing / does not. Every member is
// checked first, so a name taken by something else stops the join before
// anything is created; names an earlier join made are left as they are.
package join

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/genaforvena/bssh/internal/netfile"
)

// Runner runs one program with args, stdin from in, and returns its stdout.
// The ssh Runner reads stdin to the remote command and returns its stdout, so
// same-machine and remote commands share one code path.
type Runner func(ctx context.Context, in string, name string, args ...string) (stdout string, err error)

// connectTimeout is how long every non-interactive ssh bssh starts may spend
// reaching a machine before it gives up: an unreachable member must fail in
// bounded time instead of hanging the shell (design rule 7, acceptance row
// 4.5). It caps the TCP wait (75 s by default, and a member that drops packets
// never refuses) and, by being passed as ssh's ConnectTimeout, also cuts a
// member that accepts the connection and then never sends a banner.
const connectTimeout = 10 * time.Second

// sshArgs are the options every non-interactive ssh bssh starts gets:
// connectTimeout, and BatchMode, which makes a machine that wants a password
// fail at once instead of asking, with no terminal to ask on.
var sshArgs = []string{"-o", "ConnectTimeout=" + strconv.Itoa(int(connectTimeout/time.Second)), "-o", "BatchMode=yes"}

// SSHRunner runs commands on a machine over the system ssh, as the account in
// the network file. Local runs them directly.
func SSHRunner(m netfile.Machine) Runner { return SSHWithin(m, connectTimeout) }

// SSHWithin is SSHRunner with a shorter connection bound, for a check that
// only asks whether a member answers (such as `bssh show`): a member that does
// not answer must not cost the full wait. The bound is ssh's own
// ConnectTimeout, so a member that accepts TCP and never sends a banner is cut
// too, not only one whose packets are dropped.
func SSHWithin(m netfile.Machine, wait time.Duration) Runner {
	opts := []string{"-o", "ConnectTimeout=" + strconv.Itoa(int(wait/time.Second)), sshArgs[2], sshArgs[3]}
	return func(ctx context.Context, in string, name string, args ...string) (string, error) {
		var cmd *exec.Cmd
		if m.Local() {
			cmd = exec.CommandContext(ctx, name, args...)
		} else {
			cmd = exec.CommandContext(ctx, "ssh", append(append(opts, m.Host), append([]string{name}, args...)...)...)
			// The wait is a promise to the person watching (`bssh show`: two
			// seconds per member). ssh itself ends by then, but a child of it
			// holding the output pipe (a ControlMaster, a ProxyCommand) would
			// keep cmd.Run waiting after the kill: WaitDelay closes the pipes
			// and returns at the wait, whatever is left.
			cmd.WaitDelay = wait
		}
		cmd.Stdin = strings.NewReader(in)
		var out, errOut bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errOut
		err := cmd.Run()
		if err != nil {
			// A killed ssh exits with "signal: killed", not the context's
			// error (Go's exec prefers the process's own wait error), so a
			// caller bounding the check with a context could not tell a
			// timeout from any other failure. The context's error is the
			// cause when it is set; both are kept in the chain.
			if ctxErr := ctx.Err(); ctxErr != nil {
				err = fmt.Errorf("%w: %w", ctxErr, err)
			}
			return out.String(), fmt.Errorf("%s: %s: %w", m.Name, strings.TrimSpace(errOut.String()), err)
		}
		return out.String(), nil
	}
}

// sudoCommand runs script as root on m with the user's own terminal connected, so sudo can ask
// for the password and read the answer. The script is an argument, not stdin, for that reason; a
// remote one is quoted once more because sshd hands the words to the login shell.
func sudoCommand(ctx context.Context, m netfile.Machine, script string) *exec.Cmd {
	var cmd *exec.Cmd
	if m.Local() {
		cmd = exec.CommandContext(ctx, "sudo", "sh", "-c", script)
	} else {
		quoted := "'" + strings.ReplaceAll(script, "'", `'\''`) + "'"
		// -t stays: sudo may need the terminal for its password. Only the
		// connect timeout is added; BatchMode would suppress that prompt.
		cmd = exec.CommandContext(ctx, "ssh", "-o", "ConnectTimeout=10", "-t", m.Host, "sudo sh -c "+quoted) //nolint:gosec // the network file's destination
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd
}

// Options control what Join does.
type Options struct {
	// UseSudo runs the privileged command through sudo on a terminal, so a
	// password prompt can be answered; without it the command must already
	// have the rights (for example as root).
	UseSudo bool
	// Log receives a progress line per member; nil discards them.
	Log io.Writer
	// Skip is a BSSH_SKIP list: the named members are left out of this join,
	// with one line saying so, and an unknown name is reported.
	Skip string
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
	skip := skipMembers(n, opts.Skip, logf)

	missing, unreached, err := preflight(ctx, n, runners, skip, logf)
	if err != nil {
		return err
	}

	// One privileged command per member creates all its missing names at once.
	for i, m := range n.Machines {
		if unreached[i] != nil {
			continue // named above; nothing was checked or created there
		}
		if skip[m.Name] {
			continue // named above
		}
		if len(missing[i]) == 0 {
			logf("%s: already joined", m.Name)
			continue
		}
		in := "umask 022\n"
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
		var err error
		if opts.UseSudo {
			// sudo asks on the terminal, once per machine.
			err = sudoCommand(ctx, m, in).Run()
		} else {
			// On stdin: a multi-line argument would reach a remote sh mangled.
			_, err = runners[i](ctx, in, "sh", "-s")
		}
		if err != nil {
			// The script creates each name on its own, so what an earlier join
			// made stays: list what is there now and name only the rest, so a
			// retry after a failure (a sudo prompt, a dropped link) is not a
			// blind repeat. The listing cannot hang: a stuck mount was named
			// before this, on the local machine.
			left := created
			if out, lerr := runners[i](ctx, "for f in "+strings.Join(created, " ")+"; do [ -e \"$f\" ] || [ -L \"$f\" ] || echo \"$f\"; done", "sh"); lerr == nil {
				if fields := strings.Fields(out); len(fields) > 0 {
					left = fields
				}
			}
			return fmt.Errorf("creating %s on %s (run bssh join again to finish): %w", strings.Join(left, " "), m.Name, err)
		}
	}
	// A member left out is the join's failure: the others are joined, and running it
	// again finishes only it.
	for _, err := range unreached {
		if err != nil {
			return err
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

// skipMembers reads a BSSH_SKIP list: the members to leave out, each named in
// one line, and an unknown name reported. Row 10.4.
func skipMembers(n *netfile.Network, list string, logf func(string, ...any)) map[string]bool {
	skipped, unknown := n.ApplySkip(list)
	skip := map[string]bool{}
	for _, name := range skipped {
		skip[name] = true
		logf("%s: left out (BSSH_SKIP)", name)
	}
	for _, name := range unknown {
		logf("BSSH_SKIP names %s, which is not a machine of %s: it is skipped; bssh show %s lists them, and unset BSSH_SKIP (env -u BSSH_SKIP) to stop skipping", name, n.Name, n.Name)
	}
	return skip
}

func names(n *netfile.Network) []string {
	out := make([]string, len(n.Machines))
	for i, m := range n.Machines {
		out[i] = m.Name
	}
	return out
}

// loginHint is what to add to a member's login failure. Only a refusal of the
// key gets one: ssh in BatchMode refuses a machine that wants a password
// ("Permission denied (publickey,password)") instead of asking, and without a
// terminal the join's own sudo prompt is impossible too, so the message says
// to run the join from one. Any other error (unreachable, timeout) already
// says what is wrong and is left alone.
func loginHint(network string, err error) string {
	if !strings.Contains(err.Error(), "Permission denied") {
		return ""
	}
	return "; the key was refused (the member may want a password): run bssh join " + network + " from a terminal"
}

// preflight asks every member that will be joined whether each /<name> is free
// or already set up, and returns per member the names still to create and the
// members that could not be reached (named and left out, row 9.5). Anything
// else stops the join before anything is created.
func preflight(ctx context.Context, n *netfile.Network, runners []Runner, skip map[string]bool, logf func(string, ...any)) ([][]netfile.Machine, []error, error) {
	missing := make([][]netfile.Machine, len(n.Machines))
	unreached := make([]error, len(n.Machines))
	for i, m := range n.Machines {
		if m.Light() {
			logf("%s: light member, nothing to join", m.Name)
			continue
		}
		if skip[m.Name] {
			continue // named above
		}
		if m.Local() {
			// A mount left behind by an earlier session (sshfs over /<name>) makes
			// every check on this machine hang when its peer is gone, and no join can
			// fix it: name it here instead of waiting forever on a dead mount.
			if err := checkLocalMounts(names(n)); err != nil {
				return nil, nil, err
			}
		}
		// The check goes on stdin: sshd rejoins the remote argv with spaces, so `sh -c`
		// arguments would be mangled. Names are validated, so interpolating is safe.
		out, err := runners[i](ctx, stateScript("", m.Name, names(n)), "sh")
		if err != nil {
			err = fmt.Errorf("checking %s: %w%s", m.Name, err, loginHint(n.Name, err))
			logf("%s; leaving it out", err)
			unreached[i] = err
			continue
		}
		states := strings.Fields(out)
		if len(states) != len(n.Machines) {
			return nil, nil, fmt.Errorf("checking %s: unexpected answer %q", m.Name, out)
		}
		for j, other := range n.Machines {
			switch states[j] {
			case "done":
			case "free":
				missing[i] = append(missing[i], other)
			default:
				// A home directory is the usual reason a /<name> is taken: a
				// member's own home is already /<user>, and names are the
				// network's machine names. "remove it" said nothing a person
				// could do without deleting their home (stumble 2a9db2eb). The
				// check says only that it is taken, so the line says which
				// names are involved and the two ways out.
				what := "a directory that is not empty"
				if other.Name == m.Name {
					what = "a directory that is not the / link a join makes"
				}
				return nil, nil, fmt.Errorf("%s: /%s already exists on %s and is %s; a join cannot use it. Rename the member in %s.net, or empty that directory and run bssh join %s again",
					n.Name, other.Name, m.Name, what, n.Name, n.Name)
			}
		}
	}
	return missing, unreached, nil
}

// checkLocalMounts fails when a /<name> of this network is a mount point on
// this machine. A session mounts its members there and normally unmounts them
// when it ends; one left behind (a crashed bssh, a lost network) either hides
// the real directory or, with its peer gone, makes every path under it hang.
// Joining cannot repair that, so the error says how the user clears it.
func checkLocalMounts(names []string) error {
	return checkMounts("/proc/self/mounts", names)
}

// checkMounts is checkLocalMounts on an explicit mount table, so a test can
// hand it one.
func checkMounts(table string, names []string) error {
	f, err := os.Open(table)
	if err != nil {
		return nil // another OS: no cheap mount table, nothing to check
	}
	defer func() { _ = f.Close() }()
	mounted := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) > 1 {
			// The kernel escapes a space in a path as \040.
			mounted[strings.ReplaceAll(fields[1], `\040`, " ")] = true
		}
	}
	for _, name := range names {
		if mounted["/"+name] {
			return fmt.Errorf("/%s is mounted on this machine (a session left it behind); unmount it first, then run bssh join again (fusermount -uz /%s, or sudo umount -l /%s)", name, name, name)
		}
	}
	return nil
}
