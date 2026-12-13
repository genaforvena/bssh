package session

import (
	"bytes"
	"context"
	"errors"
	"io"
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
