package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/usage"
)

// captureStderr is captureStdout for os.Stderr.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stderr
	os.Stderr = f
	defer func() { os.Stderr = old }()
	fn()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

// TestBinaryIsNotAScript: `bssh home FILE` runs FILE as a shell script only
// when sh could read it as one: a text file. A program such as /bin/uptime is
// a command word, executable or not; reading it as a script fails on its
// first non-UTF-8 byte instead of running it.
func TestBinaryIsNotAScript(t *testing.T) {
	for _, mode := range []os.FileMode{0o644, 0o755} {
		t.Run(mode.String(), func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("BSSH_CONFIG_DIR", dir)
			state := t.TempDir()
			t.Setenv("BSSH_STATE_DIR", state) // runMain records every run; never the real log
			if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			// An ELF header with a byte a shell cannot read.
			bin := filepath.Join(t.TempDir(), "uptime")
			if err := os.WriteFile(bin, []byte{0x7f, 'E', 'L', 'F', 0x02, 0x01, 0x01, 0x00, 0x00, 0x80}, mode); err != nil {
				t.Fatal(err)
			}
			var code int
			errOut := captureStderr(t, func() { code = runMain([]string{"home", bin}) })
			if strings.Contains(errOut, "invalid UTF-8 encoding") {
				t.Errorf("bssh parsed the binary as a script: %q", errOut)
			}
			if code == 1 {
				t.Errorf("bssh home %s exited 1, a script parse error; want the shell's own answer", bin)
			}
			entries, _, err := usage.ReadLog(usage.Path(state))
			if err != nil || len(entries) != 1 {
				t.Fatalf("log: %d entries, err %v; want one", len(entries), err)
			}
			if strings.Contains(entries[0].Err, "invalid UTF-8 encoding") {
				t.Errorf("the log recorded the binary as a script: %q", entries[0].Err)
			}
		})
	}
}

// TestTextFileIsAScript: a plain text file without a shebang, not
// executable, still runs as a script (`sh FILE`), as it always did.
func TestTextFileIsAScript(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "hello.sh")
	if err := os.WriteFile(script, []byte("echo from-the-script\n"), 0o644); err != nil { //nolint:gosec // a plain text file that is not executable
		t.Fatal(err)
	}
	out := captureStdout(t, func() {
		if code := runMain([]string{"home", script}); code != 0 {
			t.Errorf("bssh home %s exited %d, want 0", script, code)
		}
	})
	if !strings.Contains(out, "from-the-script") {
		t.Errorf("a text file did not run as a script: %q", out)
	}
}

// TestScriptArgs: `bssh home FILE a b` is `sh FILE a b`: the arguments after
// the script are its $1, $2 and $#, not dropped. A program reported ARG1=[]
// ARG2=[] for a script that echoes them.
func TestScriptArgs(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "args.sh")
	body := "echo \"ARG1=[$1] ARG2=[$2] N=$#\"\n"
	if err := os.WriteFile(script, []byte(body), 0o644); err != nil { //nolint:gosec // a plain text file that is not executable
		t.Fatal(err)
	}
	out := captureStdout(t, func() {
		if code := runMain([]string{"home", script, "hello", "world"}); code != 0 {
			t.Errorf("bssh home %s hello world exited %d, want 0", script, code)
		}
	})
	if want := "ARG1=[hello] ARG2=[world] N=2"; !strings.Contains(out, want) {
		t.Errorf("script arguments: got %q, want %q", out, want)
	}
}

// TestLateInvalidUTF8IsNotAScript: the text test reads the whole file, not
// just its first block. A file that starts like a script but holds a byte
// sh cannot read further in is a command word, like a binary: read as a
// script it fails mid-file with "invalid UTF-8 encoding" instead of running.
func TestLateInvalidUTF8IsNotAScript(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "") // the machine running the tests may set one
	t.Setenv("BSSH_CONFIG_DIR", dir)
	state := t.TempDir()
	t.Setenv("BSSH_STATE_DIR", state) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// No NUL in the first block, so the old check called it text; the 0xff
	// is 600 bytes in.
	late := append([]byte("echo ok\n"), append(bytes.Repeat([]byte{'A'}, 600), 0xff, 0xfe)...)
	file := filepath.Join(t.TempDir(), "late.bin")
	if err := os.WriteFile(file, late, 0o644); err != nil { //nolint:gosec // a plain file
		t.Fatal(err)
	}
	var code int
	errOut := captureStderr(t, func() { code = runMain([]string{"home", file}) })
	if strings.Contains(errOut, "invalid UTF-8 encoding") {
		t.Errorf("bssh parsed a non-text file as a script: %q", errOut)
	}
	if code == 1 {
		t.Errorf("bssh home %s exited 1, a script parse error; want the shell's own answer", file)
	}
}

// TestRuneAtChunkBoundaryIsText: isTextFile reads 32 KiB at a time, so a
// multi-byte rune can be cut in two by a chunk end. That is not invalid text:
// a 4-byte rune starting on the last byte of the first chunk still runs as a
// script. The same rune cut by the end of the file is incomplete, and the
// file is a command word, not a broken script.
func TestRuneAtChunkBoundaryIsText(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "") // the machine running the tests may set one
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	const chunk = 32 << 10
	lead := "# " + strings.Repeat("A", chunk-3) // the rune starts at byte chunk-1
	// 4 bytes: 1 in the first chunk, 3 in the next
	emoji := []byte("😀")
	straddle := filepath.Join(t.TempDir(), "straddle.sh")
	if err := os.WriteFile(straddle, append(append([]byte(lead), emoji...), []byte("\necho from-the-script\n")...), 0o644); err != nil { //nolint:gosec // a plain text file
		t.Fatal(err)
	}
	out := captureStdout(t, func() {
		if code := runMain([]string{"home", straddle}); code != 0 {
			t.Errorf("bssh home %s exited %d, want 0", straddle, code)
		}
	})
	if !strings.Contains(out, "from-the-script") {
		t.Errorf("a rune cut by the chunk end was not read as text: %q", out)
	}

	cut := filepath.Join(t.TempDir(), "cut.sh")
	if err := os.WriteFile(cut, append([]byte(lead), emoji[:2]...), 0o644); err != nil { //nolint:gosec // a plain text file
		t.Fatal(err)
	}
	var code int
	errOut := captureStderr(t, func() { code = runMain([]string{"home", cut}) })
	if strings.Contains(errOut, "invalid UTF-8 encoding") {
		t.Errorf("bssh parsed an incomplete rune as a script: %q", errOut)
	}
	if code == 1 {
		t.Errorf("bssh home %s exited 1, a script parse error; want the shell's own answer", cut)
	}
}

// TestAliasInScriptExpands: sh and bash --posix expand an alias defined earlier
// in a script for the commands after it (POSIX 2.3.1: aliases are substituted
// in every command, not only on a terminal). bssh only expanded them when the
// interpreter was configured interactive, so `alias hi='echo hello'; hi`
// printed `bssh: "hi": no command` and exited 127.
func TestAliasInScriptExpands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("BSSH_SKIP", "") // the machine running the tests may set one
	t.Setenv("BSSH_CONFIG_DIR", dir)
	t.Setenv("BSSH_STATE_DIR", t.TempDir()) // runMain records every run; never the real log
	if err := os.WriteFile(filepath.Join(dir, "home.net"), []byte("alpha local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(t.TempDir(), "alias.sh")
	const src = "alias hi='echo hello'\nhi\nalias bye='echo bye'\nbye one\n"
	if err := os.WriteFile(script, []byte(src), 0o644); err != nil { //nolint:gosec // a plain text file
		t.Fatal(err)
	}
	var code int
	out := captureStdout(t, func() { code = runMain([]string{"home", script}) })
	if code != 0 {
		t.Errorf("bssh home %s exited %d, want 0", script, code)
	}
	if want := "hello\nbye one\n"; out != want {
		t.Errorf("alias output %q, want %q", out, want)
	}
}
