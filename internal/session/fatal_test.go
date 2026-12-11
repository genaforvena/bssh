package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

// TestFatalErrorsExit: a non-interactive (Command) run stops at a fatal
// error — a special-builtin error, an expansion error, or a failed
// assignment — instead of abandoning the line and carrying on, as POSIX
// requires and as sh and bash do. The command after the error must not
// run, and the shell's exit status is the error's, not the last line's.
// Corpus case 110-fatal-errors pins the same fatality against sh; here
// the exit status itself is pinned: exit abc, set -Z, set -o badname,
// export -Z, trap -Z and ${x:?} are 2; dot, top-level return, readonly
// assign and division by zero are 1 (sh gives 2, or 3 for return).
// ${x:?} says why: "x: parameter not set or null" (sh, dash and ash all
// exit 2 there). A failed dot is 2 like sh.
func TestFatalErrorsExit(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name    string
		command string
		code    int
	}{
		{"exit abc", "echo before; exit abc; echo after", 2},
		{"set -Z", "echo before; set -Z; echo after", 2},
		{"set -o badname", "echo before; set -o badname; echo after", 2},
		{"dot missing", "echo before; . /nonexist_xyz.sh; echo after", 2},
		{"return top level", "echo before; return 3; echo after", 1},
		{"readonly assign", "echo before; readonly x=1; x=2; echo after", 1},
		{"division by zero", "echo before; echo $((1/0)); echo after", 1},
		{"export -Z", "echo before; export -Z; echo after", 2},
		{"trap -Z", "echo before; trap -Z; echo after", 2},
		{"eval parse error", `echo before; eval "("; echo after`, 2},
		// A prefix assignment error is fatal for any command, not only
		// a special builtin (POSIX): sh aborts on `x=2 echo`.
		{"prefix assign plain", "echo before; readonly x=1; x=2 echo hi; echo after", 1},
		{"prefix assign special", "echo before; readonly x=1; x=2 :; echo after", 1},
		{"param error unset", `echo before; unset x; echo "${x:?}"; echo after`, 2},
		{"param error null", `echo before; x=; echo "${x:?}"; echo after`, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if !errors.As(err, &status) {
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if status.ExitCode() != tc.code {
				t.Errorf("exit status = %d, want %d", status.ExitCode(), tc.code)
			}
			if out.String() != "before\n" {
				t.Errorf("stdout = %q, want only the line before the fatal error", out.String())
			}
		})
	}
	// A return from a sourced file is not an error either: the line after
	// the dot still runs.
	inc := filepath.Join(t.TempDir(), "inc.sh")
	if err := os.WriteFile(inc, []byte("svar=set\nreturn 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{
		"echo before; false; echo after",
		"f() { return 3; }; f; echo rc=$? after",
		". " + inc + "; echo after svar=$svar",
		"eval false; echo after",
	} {
		var out bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: command,
			Out: &out, Err: io.Discard, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v, want nil", command, err)
		}
		if !strings.Contains(out.String(), "after") {
			t.Errorf("%q: stdout = %q, want it to reach after", command, out.String())
		}
	}
}

// TestParamErrorSaysWhy: ${x?} names the parameter and says whether it was
// unset or null, as sh does, and a message after the operator replaces that
// text. Without the fix the shell printed only "x: ".
func TestParamErrorSaysWhy(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, want string }{
		{`unset x; echo "${x:?}"`, "x: parameter not set or null\n"},
		{`x=; echo "${x:?}"`, "x: parameter not set or null\n"},
		{`unset x; echo "${x?}"`, "x: parameter not set\n"},
		{`x=; echo "${x?}"`, ""}, // a null parameter satisfies ${x?}
		{`unset x; echo "${x:?custom}"`, "x: custom\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		_ = s.shell(context.Background())
		if got := errOut.String(); got != tc.want {
			t.Errorf("%q: stderr = %q, want %q", tc.command, got, tc.want)
		}
	}
}
