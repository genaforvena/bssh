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

// TestHistoryBuiltin: the history builtin works over the shell's own list
// (the owner's `home history` used to print "history: unsupported builtin"),
// with bash's output and status. The line prefix bash puts on each message
// ("bash: line 1:") is the shell's, not the message's; here only stdout and
// the exit status of each command are pinned.
func TestHistoryBuiltin(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "hist")
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	run := func(command string) (string, int) {
		var out bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: command,
			Out: &out, Err: io.Discard, Log: io.Discard,
		}}
		_ = s.shell(context.Background())
		return out.String(), 0
	}
	for _, tc := range []struct {
		name, command, want string
	}{
		{"empty", "history", ""},
		{"record and list", "history -s one\nhistory -s 'two three'\nhistory", "    1  one\n    2  two three\n"},
		{"last n", "history -s a\nhistory -s b\nhistory -s c\nhistory 2\nhistory -- -2", "    2  b\n    3  c\n    2  b\n    3  c\n"},
		// -s takes the rest verbatim: another flag is part of the entry.
		{"rest verbatim", "history -s a -p\nhistory", "    1  a -p\n"},
		{"print expands", "history -s one\nhistory -s two\nhistory -p '!1' '!2:s/two/TWO/' plain", "one\nTWO\nplain\n"},
		{"delete", "history -s a\nhistory -s b\nhistory -s c\nhistory -d 1\nhistory -d -1\nhistory", "    1  b\n"},
		{"clear", "history -s a\nhistory -c\nhistory", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := run(tc.command)
			if got != tc.want {
				t.Errorf("stdout = %q, want %q", got, tc.want)
			}
		})
	}
	// The history file round trip, and a failed file option's status.
	if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	got, _ := run("history -s a\nhistory -s b\nhistory -w " + file + "\nhistory -c\nhistory\nhistory -r " + file + "\nhistory")
	if want := "    1  a\n    2  b\n"; got != want {
		t.Errorf("round trip = %q, want %q", got, want)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "a\nb\n" {
		t.Errorf("file = %q, %v; want %q", data, err, "a\nb\n")
	}

	// Statuses: a bad option is 2 with the usage line, a missing -d argument
	// is 2, a non-number or a bad position is 1, too many words is 1, and a
	// file option that cannot read or write its file is 1 (bash's), even
	// when another flag in the same command succeeded.
	missing := filepath.Join(dir, "missing", "h")
	for _, tc := range []struct {
		command string
		code    uint8
		line    string
	}{
		{"history -q", 2, "history: usage: history [-c] [-d offset] [n] or history -anrw [filename] or history -ps arg [arg...]"},
		{"history -d", 2, "history: usage: history [-c] [-d offset] [n] or history -anrw [filename] or history -ps arg [arg...]"},
		{"history abc", 1, "history: abc: numeric argument required"},
		{"history 1 2", 1, "history: too many arguments"},
		{"history -s a\nhistory -d 5", 1, "history: 5: history position out of range"},
		// -d words a non-number as a position, as bash does; a bare n does not.
		{"history -s a\nhistory -d x", 1, "history: x: history position out of range"},
		{"history -s a\nhistory -d 1x", 1, "history: 1x: history position out of range"},
		{"history -s a\nhistory -p '!9'", 1, "history: !9: history expansion failed"},
		{"history -w " + missing, 1, ""},
		{"history -r " + missing, 1, ""},
		{"history -n " + missing, 1, ""},
		{"history -a " + missing, 1, ""},
		// -c still clears, and the failed write does not hide it.
		{"history -s a\nhistory -cw " + missing, 1, ""},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		err := s.shell(context.Background())
		code := uint8(0)
		if err != nil {
			var status ExitStatus
			if !errors.As(err, &status) {
				t.Fatalf("%q: shell = %v", tc.command, err)
			}
			code = uint8(status)
		}
		if code != tc.code {
			t.Errorf("%q: exit %d, want %d", tc.command, code, tc.code)
		}
		if !strings.Contains(errOut.String(), tc.line) {
			t.Errorf("%q: stderr = %q, want it to hold %q", tc.command, errOut.String(), tc.line)
		}
	}
}
