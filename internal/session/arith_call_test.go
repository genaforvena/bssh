package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

// TestArithmCallIsNotZsh: `name(` in an arithmetic expansion is a math
// function call in zsh only. dash reads the name as a value and then cannot
// read `(` as an operator, so it words the error as the operator it wanted,
// or the `)` of the parenthesis it is in. Measured with dash 0.5.12.
func TestArithmCallIsNotZsh(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, command, want string }{
		{"plain", `echo $(( f(1) ))`, "bssh: 1: arithmetic expression: expecting EOF: \" f(1) \"\n"},
		{"in parentheses", `echo $(( (f(1)) ))`, "bssh: 1: arithmetic expression: expecting ')': \" (f(1)) \"\n"},
		{"after an operand", `echo $(( 1 + f(2) ))`, "bssh: 1: arithmetic expression: expecting EOF: \" 1 + f(2) \"\n"},
		{"in an untaken and arm", `echo $(( 0 && f(1) ))`, "bssh: 1: arithmetic expression: expecting EOF: \" 0 && f(1) \"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if got := errOut.String(); got != tc.want {
				t.Errorf("stderr = %q, want %q", got, tc.want)
			}
		})
	}
}
