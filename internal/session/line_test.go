package session

import (
	"strings"
	"testing"

	"mvdan.cc/sh/v3/interp"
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
		{name: "ctrl-d on text is ignored", keys: "ls\x04\n", want: "ls", run: true},
		{name: "empty line does not run", keys: "\nls\n", want: "ls", run: true},
		{name: "ctrl-d mid-line deletes under the cursor", keys: "abc\x1b[D\x1b[D\x04\n", want: "ac", run: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newLineEditor(strings.NewReader(tc.keys), &strings.Builder{})
			e.history = interp.NewHistory()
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

func TestLineEditorHistoryAndComplete(t *testing.T) {
	var out strings.Builder
	e := newLineEditor(strings.NewReader("\x1b[A\n"), &out)
	e.live = true
	e.history = interp.NewHistory()
	e.history.Add("echo first")
	line, run, _ := e.read()
	if !run || line != "echo first" {
		t.Errorf("up arrow = %q run=%v, want the previous line", line, run)
	}
	// Completion: "ec" + Tab completes a command name.
	e = newLineEditor(strings.NewReader("ec\t\n"), &out)
	e.live = true
	e.complete = func(line string, pos int) (string, []string) {
		return line[:pos] + "ho" + line[pos:], nil // "echo"
	}
	line, _, _ = e.read()
	if line != "echo" {
		t.Errorf("Tab = %q, want echo", line)
	}
}
