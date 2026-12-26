package session

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

// TestCommandP: `command -p` searches the system's default path instead of
// PATH. dash finds its own builtins there (echo, printf, true) but not a
// function, and a name the default path does not hold is "not found", 127.
// bssh used to reject -p as an illegal option, status 2.
func TestCommandP(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
	}{
		{"command -p echo path-command; echo cp=$?", "path-command\ncp=0\n", ""},
		{"f() { echo function-ran; }; command -p f; echo f=$?", "f=127\n", "bssh: \"f\": no command (no such command \"f\", and no such machine \"f\", on home: check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)\n"},
		{"PATH=/nope command -p printf '%s\\n' printf-ran", "printf-ran\n", ""},
		{"PATH=/nope command -pv true", "true\n", ""},
		{"PATH=/nope command -pV true", "true is a shell builtin\n", ""},
		{"PATH=/nope command -p nosuch_xyz; echo missing=$?", "missing=127\n", "bssh: \"nosuch_xyz\": no command (no such command \"nosuch_xyz\", and no such machine \"nosuch_xyz\", on home: check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)\n"},
		// -p is only an option of its own: a bad one is still dash's.
		{"command -p9; echo st=$?", "st=2\n", "bssh: 1: command: Illegal option -9\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q (stderr %q)", out.String(), tc.out, errOut.String())
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}
