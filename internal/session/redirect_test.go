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
