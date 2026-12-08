package session

import (
	"strings"
	"testing"
)

func TestLineEditor(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys string
		want string
		run  bool
		quit bool
	}{
		{name: "plain line", keys: "echo hi\n", want: "echo hi", run: true},
		{name: "backspace", keys: "echo zzz\b\b\bok\n", want: "echo ok", run: true},
		{name: "left arrow edits middle", keys: "echo zzok\x1b[D\x1b[D\x1b[Dz\n", want: "echo zzzok", run: true},
		{name: "ctrl-u clears", keys: "junk\x15ls\n", want: "ls", run: true},
		{name: "ctrl-c discards", keys: "junk\x03ls\n", want: "ls", run: true},
		{name: "ctrl-d on empty line quits", keys: "\x04", quit: true},
		{name: "ctrl-d on text at end of line is ignored", keys: "ls\x04\n", want: "ls", run: true},
		{name: "empty line does not run", keys: "\nls\n", want: "ls", run: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newLineEditor(strings.NewReader(tc.keys), &strings.Builder{})
			e.live = true
			line, run, quit := e.read()
			if quit != tc.quit {
				t.Fatalf("quit = %v, want %v", quit, tc.quit)
			}
			if run != tc.run {
				t.Fatalf("run = %v, want %v (line %q)", run, tc.run, line)
			}
			if run && line != tc.want {
				t.Errorf("line = %q, want %q", line, tc.want)
			}
		})
	}
}
