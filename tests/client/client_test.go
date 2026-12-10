// Package client tests tools/client/bssh, the launcher installed on a Mac or
// another Linux computer: it runs the host's bssh over ssh, so its job is to
// pick the host, quote the arguments through ssh unchanged, and keep the exit
// status. ssh itself is a stub here: no machine is contacted.
package client

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// sshStub records its arguments, one per line, and exits with $STUB_EXIT.
const sshStub = `#!/bin/sh
printf '%s\n' "$@" > "$STUB_LOG"
exit "${STUB_EXIT:-0}"
`

type plant struct {
	t    *testing.T
	root string
	home string
}

func newPlant(t *testing.T) plant {
	t.Helper()
	root := t.TempDir()
	p := plant{t: t, root: root, home: filepath.Join(root, "home")}
	for _, d := range []string{"stubs", "home"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	script, err := os.ReadFile("../../tools/client/bssh")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "bssh"), script, 0o750); err != nil { //nolint:gosec // the launcher must be executable
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "stubs/ssh"), []byte(sshStub), 0o750); err != nil { //nolint:gosec // the stub must be executable
		t.Fatal(err)
	}
	return p
}

// run runs the launcher with no terminal on either end, so it must use -T.
func (p plant) run(env []string, args ...string) (int, string) {
	p.t.Helper()
	cmd := exec.Command("/bin/sh", append([]string{filepath.Join(p.root, "bssh")}, args...)...)
	cmd.Env = append([]string{
		"HOME=" + p.home,
		"PATH=" + filepath.Join(p.root, "stubs") + ":" + os.Getenv("PATH"),
		"STUB_LOG=" + filepath.Join(p.root, "ssh.log"),
	}, env...)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), string(out)
	}
	if err != nil {
		p.t.Fatal(err)
	}
	return 0, string(out)
}

func (p plant) sshArgs() []string {
	p.t.Helper()
	b, err := os.ReadFile(filepath.Join(p.root, "ssh.log"))
	if err != nil {
		p.t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

func TestNoHostSaysWhereToPutIt(t *testing.T) {
	p := newPlant(t)
	code, out := p.run(nil, "show", "home")
	if code != 2 {
		t.Fatalf("exit %d, want 2: %s", code, out)
	}
	if !strings.Contains(out, "~/.config/bssh/host") || !strings.Contains(out, "BSSH_HOST") {
		t.Fatalf("error does not say where to set the host: %q", out)
	}
}

func TestHostFromEnvAndFile(t *testing.T) {
	for name, setup := range map[string]func(p plant) []string{
		"env": func(plant) []string { return []string{"BSSH_HOST=alpha"} },
		"file": func(p plant) []string {
			dir := filepath.Join(p.home, ".config/bssh")
			if err := os.MkdirAll(dir, 0o750); err != nil {
				p.t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "host"), []byte("alpha\nignored\n"), 0o600); err != nil {
				p.t.Fatal(err)
			}
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := newPlant(t)
			code, out := p.run(setup(p), "show", "home")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, out)
			}
			args := p.sshArgs()
			if len(args) < 3 || args[0] != "-T" || args[1] != "alpha" {
				t.Fatalf("ssh arguments %q, want -T alpha ...", args)
			}
			if !strings.HasSuffix(args[2], "'show' 'home'") {
				t.Fatalf("command %q does not carry the arguments", args[2])
			}
		})
	}
}

func TestArgumentsSurviveQuoting(t *testing.T) {
	p := newPlant(t)
	code, out := p.run([]string{"BSSH_HOST=alpha"}, "cat", "a b", "it's", "", "$HOME")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	want := "~/.local/bin/bssh 'cat' 'a b' 'it'\\''s' '' '$HOME'"
	if got := p.sshArgs()[2]; got != want {
		t.Fatalf("command\n got %q\nwant %q", got, want)
	}
}

func TestExitStatusIsSSHs(t *testing.T) {
	p := newPlant(t)
	code, out := p.run([]string{"BSSH_HOST=alpha", "STUB_EXIT=7"}, "show", "home")
	if code != 7 {
		t.Fatalf("exit %d, want ssh's 7: %s", code, out)
	}
}

func TestRemoteBinaryOverride(t *testing.T) {
	p := newPlant(t)
	code, out := p.run([]string{"BSSH_HOST=alpha", "BSSH_REMOTE_BIN=/opt/bssh/bin/bssh"}, "show", "home")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, out)
	}
	if got := p.sshArgs()[2]; !strings.HasPrefix(got, "/opt/bssh/bin/bssh 'show' 'home'") {
		t.Fatalf("command %q does not run the binary BSSH_REMOTE_BIN names", got)
	}
}
