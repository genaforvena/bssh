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

// TestRedirectOpenErrorWordsLikeDash: a failed redirection says what dash
// says: "cannot open FILE: No such file" for input, "cannot create FILE:
// ..." for output, with dash's reason text ("Directory nonexistent", "File
// exists", "Is a directory") instead of Go's `open FILE: reason`. The
// owner's usage log kept failing on the Go wording.
func TestRedirectOpenErrorWordsLikeDash(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "exists")
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, want string
	}{
		{"cat < " + filepath.Join(dir, "nofile"), "cannot open " + filepath.Join(dir, "nofile") + ": No such file"},
		// An empty path (the owner's countlines.sh: wc -l < ""): dash says
		// "cannot open : No such file", naming nothing after "open", not
		// Go's `open : no such file or directory`.
		{`wc -l < ""`, "cannot open : No such file"},
		{"echo x > " + filepath.Join(dir, "nodir", "f"), "cannot create " + filepath.Join(dir, "nodir", "f") + ": Directory nonexistent"},
		{"set -C; echo a > " + existing + "; echo b > " + existing, "cannot create " + existing + ": File exists"},
		{"echo x > " + dir, "cannot create " + dir + ": Is a directory"},
		// ENOTDIR, ELOOP and ENAMETOOLONG: dash's short reason text, not
		// Go's "not a directory"/"too many levels"/"file name too long".
		{"echo x > " + filepath.Join(dir, "exists", "x"), "cannot create " + filepath.Join(dir, "exists", "x") + ": Directory nonexistent"},
		{"cat < " + filepath.Join(dir, "exists", "x"), "cannot open " + filepath.Join(dir, "exists", "x") + ": No such file"},
		{"echo x > " + strings.Repeat("x", 5000), "File name too long"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		err := s.shell(context.Background())
		var status ExitStatus
		if !errors.As(err, &status) || status.ExitCode() != 2 {
			t.Fatalf("%q: shell = %v, want exit status 2", tc.command, err)
		}
		if !strings.Contains(errOut.String(), tc.want) {
			t.Errorf("%q: stderr = %q, want %q", tc.command, errOut.String(), tc.want)
		}
	}
}

// TestRedirectOpenErrorNamesPathAsTyped: dash names the redirect's path as
// the user typed it; the open handler joins a relative path with the shell's
// directory, so bssh used to print the joined, absolute path.
func TestRedirectOpenErrorNamesPathAsTyped(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, want string }{
		{"echo x > nodir/f", "cannot create nodir/f: Directory nonexistent"},
		{"cat < nodir/f", "cannot open nodir/f: No such file"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		err := s.shell(context.Background())
		var status ExitStatus
		if !errors.As(err, &status) || status.ExitCode() != 2 {
			t.Fatalf("%q: shell = %v, want exit status 2", tc.command, err)
		}
		if !strings.Contains(errOut.String(), tc.want) {
			t.Errorf("%q: stderr = %q, want %q", tc.command, errOut.String(), tc.want)
		}
		if strings.Contains(errOut.String(), dir) {
			t.Errorf("%q: stderr = %q, names the absolute path %q", tc.command, errOut.String(), dir)
		}
	}
}

// TestCatShortcutOpenErrorOnce: `$(<missing)` prints dash's line once and
// leaves the substitution's status at 2; bssh printed a second Go line and
// reported 0, so `x=$(<missing)` did not fail and errexit did not act.
func TestCatShortcutOpenErrorOnce(t *testing.T) {
	t.Chdir(t.TempDir())
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out, err string }{
		{`$(<nodir/f); echo "rc=$?"`, "rc=2\n", "cannot open nodir/f: No such file\n"},
		{`x=$(<nodir/f); echo "rc=$? x=[$x]"`, "rc=2 x=[]\n", "cannot open nodir/f: No such file\n"},
		{`set -e; x=$(<nodir/f); echo after`, "", "cannot open nodir/f: No such file\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		_ = s.shell(context.Background())
		if got := out.String(); got != tc.out {
			t.Errorf("%q: stdout = %q, want %q", tc.command, got, tc.out)
		}
		if got := errOut.String(); !strings.HasSuffix(got, tc.err) || strings.Count(got, "\n") != strings.Count(tc.err, "\n") {
			t.Errorf("%q: stderr = %q, want one line ending in %q", tc.command, got, tc.err)
		}
	}
}

// `<>` opens a file for reading and writing: on fd 0 when no descriptor is
// named, and on 1 or 2 when one is. bssh used to reject a `<>` without an
// explicit descriptor (`unhandled redirect op: <>`), though dash accepts it.
func TestReadWriteRedirectOnStdFds(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	for _, tc := range []struct{ command, out, file string }{
		{"exec 1<>F; echo hi", "", "hi\ndef\n"},
		{"read x 0<>F; echo \"x=$x\"", "x=abcdef\n", "abcdef\n"},
		{"read x <>F; echo \"x=$x\"", "x=abcdef\n", "abcdef\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			// One file name for every subtest: a subtest's own TempDir
			// path carries its name, `$x` and `=` included, and the shell
			// would expand it.
			file := filepath.Join(dir, "rw")
			if err := os.WriteFile(file, []byte("abcdef\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: strings.ReplaceAll(tc.command, "F", file),
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != tc.file {
				t.Errorf("file = %q, %v; want %q", got, err, tc.file)
			}
		})
	}
}

// `>&N` and `<&N` name the standard descriptors too: `2>&0` points stderr
// where stdin points, `>&0` points stdout there, and `0<&1` is accepted
// even when stdout is not a readable descriptor (a later read then fails,
// as under dash). bssh said `unhandled >& arg: "0"` and `unhandled <& arg:
// "1"`, from tests/corpus/known-divergence/dup-std-fds.sh.
func TestDupStdFds(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	for _, tc := range []struct {
		name, command string
		in, out, err  string
		file          string
	}{
		// stderr becomes a copy of stdin: a write to 2 lands in stdin's file.
		{name: "2>&0", command: "exec 2>&0\necho e >&2", in: "", file: "e\n"},
		// stdout becomes a copy of stdin: echo writes into stdin's file.
		{name: ">&0", command: "echo hi >&0", in: "", file: "hi\n"},
		// 0<&1 is accepted; a read then fails, as it does under dash.
		{name: "0<&1", command: "exec 0<&1\nread x\necho st=$?", in: "abc\n", out: "st=1\n", file: "abc\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(dir, "in")
			if err := os.WriteFile(file, []byte(tc.in), 0o600); err != nil {
				t.Fatal(err)
			}
			in, err := os.OpenFile(file, os.O_RDWR, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = in.Close() }()
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: in, Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
			if got := errOut.String(); got != tc.err {
				t.Errorf("stderr = %q, want %q", got, tc.err)
			}
			if got, err := os.ReadFile(file); err != nil || string(got) != tc.file {
				t.Errorf("file = %q, %v; want %q", got, err, tc.file)
			}
		})
	}
}
