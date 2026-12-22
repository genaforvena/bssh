package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/genaforvena/bssh/internal/netfile"
	"mvdan.cc/sh/v3/interp"
)

// TestFatalErrorsExit: a non-interactive (Command) run stops at a fatal
// error — a special-builtin error, an expansion error, or a failed
// assignment — instead of abandoning the line and carrying on, as POSIX
// requires and as sh and bash do. The command after the error must not
// run, and the shell's exit status is the error's, not the last line's.
// Corpus case 110-fatal-errors pins the same fatality against sh; here
// the exit status itself is pinned: exit abc, set -Z, set -o badname,
// export -Z, trap -Z and ${x:?} are 2; dot, readonly assign and division
// by zero are 2 as in dash, and top-level return is its own status (3), as
// dash exits with it.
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
		{"return top level", "echo before; return 3; echo after", 3},
		{"readonly assign", "echo before; readonly x=1; x=2; echo after", 2},
		{"division by zero", "echo before; echo $((1/0)); echo after", 2},
		{"export -Z", "echo before; export -Z; echo after", 2},
		{"trap -Z", "echo before; trap -Z; echo after", 2},
		{"eval parse error", `echo before; eval "("; echo after`, 2},
		// A prefix assignment error is fatal for any command, not only
		// a special builtin (POSIX): sh aborts on `x=2 echo`.
		{"prefix assign plain", "echo before; readonly x=1; x=2 echo hi; echo after", 1},
		{"prefix assign special", "echo before; readonly x=1; x=2 :; echo after", 1},
		{"param error unset", `echo before; unset x; echo "${x:?}"; echo after`, 2},
		{"param error null", `echo before; x=; echo "${x:?}"; echo after`, 2},
		// local is not a POSIX special builtin, but dash and ash make its
		// error fatal (2) in a non-interactive shell all the same.
		{"local outside a function", "echo before; local x=1; echo after", 2},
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

// TestDotMissingFileMessage: `.` on a file that does not exist names the
// builtin and the file as sh does (": .: cannot open FILE: No such file"),
// not the Go open error, and is fatal with status 2.
func TestDotMissingFileMessage(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	var out, errOut bytes.Buffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Command: ". /nonexist_xyz.sh; echo after",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	var status ExitStatus
	err := s.shell(context.Background())
	if !errors.As(err, &status) || status.ExitCode() != 2 {
		t.Fatalf("shell = %v, want exit status 2", err)
	}
	if want := "bssh: 1: .: cannot open /nonexist_xyz.sh: No such file\n"; errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want nothing after a fatal dot", out.String())
	}
}

// TestDotNameNotFoundMessage: `. nosuch` searches PATH for a name without
// a slash, and dash says ".: nosuch: not found" (status 2), not the open
// error of the fallback path. bssh said ".: cannot open nosuch: No such
// file".
func TestDotNameNotFoundMessage(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	var out, errOut bytes.Buffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Command: ". nosuch_xyz.sh; echo after",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	var status ExitStatus
	err := s.shell(context.Background())
	if !errors.As(err, &status) || status.ExitCode() != 2 {
		t.Fatalf("shell = %v, want exit status 2", err)
	}
	if want := "bssh: 1: .: nosuch_xyz.sh: not found\n"; errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
}

// TestDotDirectoryIsSilent: dash opens a directory for `.` and ignores the
// read error, so `. /tmp` runs nothing, prints nothing and succeeds, and the
// line after it runs. bssh parsed the directory and said "source: read /tmp:
// is a directory" with status 1.
func TestDotDirectoryIsSilent(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	for _, tc := range []struct{ name, command string }{
		{"path with slash", ". " + dir + `; echo status=$?`},
		{"dot slash", ". ./; echo status=$?"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
			}
			if want := "status=0\n"; out.String() != want {
				t.Errorf("stdout = %q, want %q", out.String(), want)
			}
			if errOut.Len() != 0 {
				t.Errorf("stderr = %q, want nothing", errOut.String())
			}
		})
	}
}

// TestScriptExitTrapOnce: a script's EXIT trap runs once, at its end, not
// once per line: `trap 'echo bye' EXIT` then two lines prints bye once, as
// dash does. It runs for a parse error too, with $? 2 (dash prints the
// syntax error, then runs the trap and exits 2), and an exit in it decides
// the status. bssh used to run it at the end of every line.
func TestScriptExitTrapOnce(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, script, out string
		code              int
	}{
		{"two lines", "trap 'echo bye' EXIT\necho one\necho two\n", "one\ntwo\nbye\n", 0},
		{"false line", "trap 'echo bye-$?' EXIT\nfalse\n", "bye-1\n", 1},
		{"exit keeps its status", "trap 'echo bye' EXIT\necho one\nexit 3\n", "one\nbye\n", 3},
		{"trap exit wins", "trap 'exit 7' EXIT\necho one\n", "one\n", 7},
		{"parse error", "trap 'echo bye-$?' EXIT\necho one\nfi\n", "one\nbye-2\n", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "trap.sh")
			if err := os.WriteFile(path, []byte(tc.script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			var status ExitStatus
			switch {
			case tc.code == 0:
				if err != nil {
					t.Fatalf("shell = %v (stderr %q), want nil", err, errOut.String())
				}
			case !errors.As(err, &status) || status.ExitCode() != tc.code:
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// TestScriptParseErrorExits2: a script that does not parse exits 2 with the
// message on stderr, as sh and bash --posix do (dash: 2, "Syntax error").
// sh reads and runs a script a line at a time, so the complete lines before
// the bad one have run: `echo before` prints, and the half-typed `if` does
// not. A first line that does not parse runs nothing.
func TestScriptParseErrorExits2(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	// want is stderr without the script's path, which is a temp dir: dash
	// 0.5.12 names the line, and for an error at the end of the input the
	// line after the last one.
	for _, tc := range []struct{ name, script, out, want string }{
		{"missing fi", "echo before\nif true; then\n", "before\n", `: 3: Syntax error: end of file unexpected (expecting "fi")`},
		{"stray brace", "}\n", "", `: 1: Syntax error: "}" unexpected`},
		{"unterminated quote", "echo \"unterminated\n", "", ": 2: Syntax error: Unterminated quoted string"},
		{"error after complete lines", "echo one\nfi\necho two\n", "one\n", `: 2: Syntax error: "fi" unexpected`},
		// A line that ends incomplete and later fails runs nothing of it:
		// sh parses the whole line before it runs any of it.
		{"error after an incomplete line", "echo one; b |\n", "", ": 2: Syntax error: end of file unexpected"},
		{"error after an incomplete line, later", "echo one; if true\nthen echo two\n", "", `: 3: Syntax error: end of file unexpected (expecting "fi")`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "bad.sh")
			if err := os.WriteFile(path, []byte(tc.script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q: only the complete lines before the parse error run", out.String(), tc.out)
			}
			if got := errOut.String(); !strings.HasPrefix(got, path) || !strings.HasSuffix(got, tc.want+"\n") {
				t.Errorf("stderr = %q, want %q followed by %q", got, path, tc.want)
			}
		})
	}
}

// TestScriptArithErrorKeepsEarlierStmts: an arithmetic error is not a
// syntax error. dash runs the statements before it on the line, then
// reports it and exits 2: `echo before; echo $((1+))` prints `before`,
// where a stray `fi` prints nothing of its line.
func TestScriptArithErrorKeepsEarlierStmts(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	path := filepath.Join(t.TempDir(), "arith.sh")
	if err := os.WriteFile(path, []byte("echo before; echo $((1+)); echo after\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Script: path,
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	var status ExitStatus
	err := s.shell(context.Background())
	if !errors.As(err, &status) || status.ExitCode() != 2 {
		t.Fatalf("shell = %v, want exit status 2", err)
	}
	if got, want := out.String(), "before\n"; got != want {
		t.Errorf("stdout = %q, want %q: dash runs the line's earlier statements before an arith error", got, want)
	}
	if got := errOut.String(); !strings.HasSuffix(got, `: 1: arithmetic expression: expecting primary: "1+"`+"\n") {
		t.Errorf("stderr = %q, want the arith error at line 1", got)
	}
}

// TestScriptArithReadonlyWording: an assignment to a read-only variable in
// $(( )) is dash's bare `name: is read only`, not an `arithmetic expression:`
// wrapper quoting the expression. Measured against dash 0.5.12, which
// reports it per line and continues the script's next lines, so each line is
// its own shell here.
func TestScriptArithReadonlyWording(t *testing.T) {
	for _, expr := range []string{"i = 1", "i += 1", "1 + (i = 1)", "x = i = 1"} {
		t.Run(expr, func(t *testing.T) {
			n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
			path := filepath.Join(t.TempDir(), "ro.sh")
			script := "readonly i=5\n( echo $((" + expr + ")) )\necho st=$?\n"
			if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if err != nil && (!errors.As(err, &status) || status.ExitCode() != 0) {
				t.Fatalf("shell = %v, want exit status 0", err)
			}
			if got, want := errOut.String(), path+": 2: i: is read only\n"; got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
			if got, want := out.String(), "st=2\n"; got != want {
				t.Errorf("stdout = %q, want %q", got, want)
			}
		})
	}
}

// TestNotAloneMatchesDash: `!` with no command after it is worded as dash
// words it. dash reads `!` as an ordinary word and fails only when it wants
// a command next, so the message is the generic one for what follows:
// `";" unexpected`, `"&&" unexpected`, `newline unexpected`, `end of file
// unexpected`, and for a second `!` just `"!" unexpected`. bssh used to say
// "`!` cannot form a statement alone" or "cannot negate a command multiple
// times", naming the construct where dash names the token.
func TestNotAloneMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, script, want string }{
		{"semicolon", "! ;\n", `Syntax error: ";" unexpected`},
		{"and-and", "! &&\n", `Syntax error: "&&" unexpected`},
		{"pipe", "! |\n", `Syntax error: "|" unexpected`},
		{"pipe-and", "! |&\n", `Syntax error: "|" unexpected`},
		{"semi-and", "! ;&\n", `Syntax error: ";" unexpected`},
		{"double-semi", "! ;;\n", `Syntax error: ";;" unexpected`},
		{"right paren", "! )\n", `Syntax error: ")" unexpected`},
		{"in subshell", "( ! ; )\n", `Syntax error: ";" unexpected`},
		{"newline", "!\n", `Syntax error: newline unexpected`},
		{"newline then fi", "!\nfi\n", `Syntax error: newline unexpected`},
		{"end of file", "!", `Syntax error: end of file unexpected`},
		{"double bang", "! !\n", `Syntax error: "!" unexpected`},
		{"double bang word", "! ! a\n", `Syntax error: "!" unexpected`},
		{"keyword", "! do\n", `Syntax error: "do" unexpected`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "not.sh")
			if err := os.WriteFile(path, []byte(tc.script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if !strings.Contains(errOut.String(), tc.want) {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.want)
			}
		})
	}
}

// TestInKeywordMatchesDash: `in` in command position is a parse error in
// dash, `Syntax error: "in" unexpected`, not a command to run. bssh ran it
// as a command (`"in": no command`, status 127; and `! in` succeeded),
// since only the parser's case/for clauses knew the word. It is a stray
// keyword now, like `fi` or `do`. `echo in`, `in=1` and a case pattern
// are not command position and still work.
func TestInKeywordMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, script, want string }{
		{"alone", "in\n", `Syntax error: "in" unexpected`},
		{"with a word", "in x\n", `Syntax error: "in" unexpected`},
		{"after a bang", "! in\n", `Syntax error: "in" unexpected`},
		{"in a block", "{ in; }\n", `Syntax error: "in" unexpected`},
		{"if condition", "if in; then :; fi\n", `Syntax error: "in" unexpected`},
		{"function name", "in() { :; }\n", `Syntax error: "in" unexpected`},
		{"after a pipe", "a | in\n", `Syntax error: "in" unexpected`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "in.sh")
			if err := os.WriteFile(path, []byte(tc.script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if !strings.Contains(errOut.String(), tc.want) {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.want)
			}
		})
	}
}

// TestPipeAndAndWordingMatchesDash: a binary operator with no statement
// after it is worded by dash as the token it found, not by naming the
// operator: `a | ;` is `Syntax error: ";" unexpected`, `echo a |` is
// `end of file unexpected`. bssh named the operator instead ("`|` must be
// followed by a statement"). dash also skips blank lines after the operator, so
// `a |\n\n;` fails at line 3 with the same wording, and
// `echo hi |\n\ncat` runs. Measured with dash 0.5.12.
func TestPipeAndAndWordingMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, script, want string }{
		{"pipe semicolon", "a | ;\n", `Syntax error: ";" unexpected`},
		{"pipe paren", "a | )\n", `Syntax error: ")" unexpected`},
		{"pipe and", "a | &&\n", `Syntax error: "&&" unexpected`},
		{"pipe background", "a | &\n", `Syntax error: "&" unexpected`},
		{"pipe end of file", "echo a |\n", `Syntax error: end of file unexpected`},
		{"pipe blank lines", "a |\n\n;\n", `: 3: Syntax error: ";" unexpected`},
		{"and semicolons", "a && ;;\n", `Syntax error: ";;" unexpected`},
		{"and paren", "a && )\n", `Syntax error: ")" unexpected`},
		{"and blank lines end", "a &&\n\n", `Syntax error: end of file unexpected`},
		{"pipe in block", "{ a | ; }\n", `Syntax error: ";" unexpected`},
		// A missing word after a redirect: dash names the token it found,
		// and a newline right after the operator is its own error (the
		// redirect never continues on the next line). Measured with dash
		// 0.5.12: `a >` is `end of file unexpected`, `a > ;` is
		// `";" unexpected`, `a >\n;` is `2: Syntax error: newline
		// unexpected`.
		{"redirect semicolon", "a > ;\n", `Syntax error: ";" unexpected`},
		{"redirect pipe", "a > |\n", `Syntax error: "|" unexpected`},
		{"redirect paren", "a > )\n", `Syntax error: ")" unexpected`},
		{"redirect and", "a > &&\n", `Syntax error: "&&" unexpected`},
		{"redirect end of file", "a >\n", `Syntax error: newline unexpected`},
		{"redirect fd end of file", "echo >&\n", `Syntax error: newline unexpected`},
		{"redirect newline then semicolon", "a >\n;\n", `: 2: Syntax error: newline unexpected`},
		{"heredoc semicolon", "a << ;\n", `Syntax error: ";" unexpected`},
		// A bare `!` where dash wants a command next: dash reads it as an
		// ordinary word and fails on what follows, except in a pipeline
		// where it names the `!` itself. Measured with dash 0.5.12.
		{"pipe bang", "echo a | !\n", `Syntax error: "!" unexpected`},
		{"pipe bang command", "echo a | ! cat\n", `Syntax error: "!" unexpected`},
		{"pipe bang semicolon", "echo a | ! ;\n", `Syntax error: "!" unexpected`},
		{"double bang", "! !\n", `Syntax error: "!" unexpected`},
		{"and bang semicolon", "a && ! ;\n", `Syntax error: ";" unexpected`},
		{"and bang end of file", "a && !\n", `Syntax error: newline unexpected`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "op.sh")
			if err := os.WriteFile(path, []byte(tc.script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if !strings.Contains(errOut.String(), tc.want) {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.want)
			}
		})
	}
	// Blank lines after the operator are not an error when a statement follows.
	path := filepath.Join(t.TempDir(), "ok.sh")
	if err := os.WriteFile(path, []byte("echo hi |\n\ncat\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Script: path,
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v, want success", err)
	}
	if got := out.String(); got != "hi\n" {
		t.Errorf("stdout = %q, want %q", got, "hi\n")
	}
}

// TestScriptBackgroundSurvivesLine: a background job belongs to the shell,
// not to the line that started it. A script runs line by line, each line in
// its own Run, and the job must outlive that Run: a later line's `wait`
// waits for it and sees its file, as in dash. bssh cancelled the job when
// its line ended, so `wait` returned at once with "context canceled".
// Only a process-signal channel makes Run give each line a cancellable
// context, so the channel is registered as Run does: without it the bug
// cannot show.
func TestScriptBackgroundSurvivesLine(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, interp.ProcessSignals...)
	defer signal.Stop(signals)
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	script := "( echo hi > " + out + " ) &\nwait\ncat " + out + "\n"
	path := filepath.Join(dir, "bg.sh")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	var stdout, errOut syncBuffer
	s := &session{net: n, signals: signals, opts: Options{
		In: strings.NewReader(""), Script: path,
		Out: &stdout, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	if got := stdout.String(); got != "hi\n" {
		t.Errorf("stdout = %q, want %q: wait must cover the earlier line's job", got, "hi\n")
	}
}

// TestBuiltinErrorPrefix: a builtin's error names the script and the line of
// the statement that failed, as sh does ("FILE: 2: shift: ..."), not the line
// of a function's caller: a function body and a sourced file report their own
// line. A program typed line by line (-c) has the shell's name instead of a
// file's.
func TestBuiltinErrorPrefix(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	script := write("pref.sh", "echo one\n\nset a\nshift 5\n")
	fn := write("fn.sh", "f() {\n\tshift 5\n}\nf\n")
	inc := write("inc.sh", "shift 5\n")
	main := write("main.sh", ". "+inc+"\n")
	for _, tc := range []struct {
		name, script, command string
		want                  string
	}{
		{"script", script, "", script + ": 4: shift: can't shift that many\n"},
		{"function body", fn, "", fn + ": 2: shift: can't shift that many\n"},
		{"sourced file", main, "", main + ": 1: shift: can't shift that many\n"},
		{"command text", "", "set a\n\nshift 5", "bssh: 3: shift: can't shift that many\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: tc.script, Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if got := errOut.String(); got != tc.want {
				t.Errorf("stderr = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestParamErrorSaysWhy: ${x?} names the parameter and says whether it was
// unset or null, as sh does, and a message after the operator replaces that
// text. Under set -u an unset parameter is the same message, not bash's
// "unbound variable". Each error names the script and line like dash does
// ("bssh: 1: x: parameter not set"); without the fix the shell printed only
// "x: " or "x: unbound variable".
func TestParamErrorSaysWhy(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	script := filepath.Join(dir, "unset.sh")
	if err := os.WriteFile(script, []byte("echo one\nset -u\necho $nope\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, script, command, want string }{
		{"unset :?", "", `unset x; echo "${x:?}"`, "bssh: 1: x: parameter not set or null\n"},
		{"null :?", "", `x=; echo "${x:?}"`, "bssh: 1: x: parameter not set or null\n"},
		{"unset ?", "", `unset x; echo "${x?}"`, "bssh: 1: x: parameter not set\n"},
		{"null ?", "", `x=; echo "${x?}"`, ""}, // a null parameter satisfies ${x?}
		{"custom message", "", `unset x; echo "${x:?custom}"`, "bssh: 1: x: custom\n"},
		{"set -u unset", "", `set -u; echo $x`, "bssh: 1: x: parameter not set\n"},
		{"set -u quoted", "", `set -u; echo "${x}"`, "bssh: 1: x: parameter not set\n"},
		{"set -u positional", "", `set -u; echo $1`, "bssh: 1: 1: parameter not set\n"},
		{"set -u in a script", script, "", script + ": 3: nope: parameter not set\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: tc.script, Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if got := errOut.String(); got != tc.want {
				t.Errorf("stderr = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestBadSubstitutionMatchesDash: an indirect expansion naming something
// which is not a parameter is dash's `Bad substitution`, with the script
// and line, and it exits a script with status 2. bssh used to say
// `a: invalid indirect expansion` (or, for a value that is not a name,
// `a b: invalid variable name`) with status 1.
func TestBadSubstitutionMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command, want string
		code                int
	}{
		{"unset name", "echo ${!a}", "bssh: 1: Bad substitution\n", 2},
		{"value not a name", "x='a b'; echo ${!x}", "bssh: 1: Bad substitution\n", 2},
		{"stops the script", "echo ${!a}; echo after", "bssh: 1: Bad substitution\n", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if !errors.As(err, &status) || status.ExitCode() != tc.code {
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if got := errOut.String(); got != tc.want {
				t.Errorf("stderr = %q, want %q", got, tc.want)
			}
			if got := out.String(); got != "" {
				t.Errorf("stdout = %q, want nothing after the error", got)
			}
		})
	}
}

// TestBadSubstitutionEndsTheChild: dash's parser accepts a bad expansion
// like ${a b} and rejects it when the expansion runs, so when it runs in a
// child of the line -- a subshell, a pipeline element, a command substitution
// -- only that child ends, and the rest of the script carries on. At top
// level the shell itself ends, with status 2. Measured with dash 0.5.12.
func TestBadSubstitutionEndsTheChild(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, script, wantOut, wantErr string
		code                           int
	}{
		{"subshell", "( echo ${a b} ); echo after\n", "after\n", "bssh: 1: Bad substitution\n", 0},
		{"caught", "( echo ${a b} ) || echo caught\n", "caught\n", "bssh: 1: Bad substitution\n", 0},
		{"pipeline element", "echo ${a b} | cat; echo after\n", "after\n", "bssh: 1: Bad substitution\n", 0},
		{"command substitution", "x=$(echo ${a b}); echo after\n", "after\n", "bssh: 1: Bad substitution\n", 0},
		// At top level the error ends the shell, so `after` never runs.
		{"top level", "echo ${a b}; echo after\n", "", "bssh: 1: Bad substitution\n", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A pipeline's commands write from their own goroutines.
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In:  strings.NewReader(tc.script),
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if tc.code == 0 {
				if err != nil {
					t.Fatalf("shell = %v, want success", err)
				}
			} else if !errors.As(err, &status) || status.ExitCode() != tc.code {
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if got := out.String(); got != tc.wantOut {
				t.Errorf("stdout = %q, want %q", got, tc.wantOut)
			}
			if got := errOut.String(); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
		})
	}
}

// TestArithmErrorSaysWhere: an error in $(( )) says what failed and quotes
// the expression, with the script and line, and exits 2, as dash does
// ("bssh: 1: arithmetic expression: division by zero: "1/0""). The spacing
// inside the expression is kept, as dash keeps it.
func TestArithmErrorSaysWhere(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	script := filepath.Join(dir, "arith.sh")
	if err := os.WriteFile(script, []byte("echo one\necho $(( 1 % 0 ))\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, script, command, want string
	}{
		{"division", "", "echo $((1/0))", "bssh: 1: arithmetic expression: division by zero: \"1/0\"\n"},
		{"spacing kept", "", "echo $(( 1 % 0 ))", "bssh: 1: arithmetic expression: division by zero: \" 1 % 0 \"\n"},
		// dash has no `**` token: it is two stars, so `2**-1` has no primary after the second.
		{"no power", "", "echo $((2**-1))", "bssh: 1: arithmetic expression: expecting primary: \"2**-1\"\n"},
		// A runtime error quotes the expression as dash evaluated it,
		// expansions replaced (`dash` expands the whole expansion first).
		// A parse error still quotes the source: bssh parses the line before
		// it runs it (known-divergence/arith-error-quotes-expanded.sh).
		// Measured with dash 0.5.12.
		{"expanded at a division", "", "y=0; echo $(( 1 / $y ))", "bssh: 1: arithmetic expression: division by zero: \" 1 / 0 \"\n"},
		{"in a script", script, "", script + ": 2: arithmetic expression: division by zero: \" 1 % 0 \"\n"},
		// A single bad token: dash stops a number at its first bad digit
		// ("08" is "0" then "8") and expects an operator, while a token
		// that begins no primary makes it expect one.
		{"bad octal", "", "echo $((08))", "bssh: 1: arithmetic expression: expecting EOF: \"08\"\n"},
		{"bad hex", "", "echo $(( 0x ))", "bssh: 1: arithmetic expression: expecting EOF: \" 0x \"\n"},
		{"junk after a name", "", "echo $((x@))", "bssh: 1: arithmetic expression: expecting EOF: \"x@\"\n"},
		{"no primary", "", "echo $(( @ ))", "bssh: 1: arithmetic expression: expecting primary: \" @ \"\n"},
		// Inside parentheses a token that begins no primary still makes
		// dash expect one; only a token that starts a primary leaves it
		// waiting for the `)` (`$(( (08) ))`). Measured with dash 0.5.12.
		{"no primary in parentheses", "", "echo $(( ( @ ) ))", "bssh: 1: arithmetic expression: expecting primary: \" ( @ ) \"\n"},
		{"no primary in parentheses, spaced", "", "echo $(( (@@) ))", "bssh: 1: arithmetic expression: expecting primary: \" (@@) \"\n"},
		// After an operator with no value read yet, a token that starts no
		// primary is the primary dash wanted, not the operator after one:
		// `$(( @ 2 ))` is "expecting primary", while a value before the
		// junk keeps "expecting EOF" (`$(( 1 @ 2 ))`). Measured with dash
		// 0.5.12.
		{"no primary after an operator", "", "echo $(( @ 2 ))", "bssh: 1: arithmetic expression: expecting primary: \" @ 2 \"\n"},
		{"no primary after a binary operator", "", "echo $(( 1 + @ 2 ))", "bssh: 1: arithmetic expression: expecting primary: \" 1 + @ 2 \"\n"},
		{"junk after a value", "", "echo $(( 1 @ 2 ))", "bssh: 1: arithmetic expression: expecting EOF: \" 1 @ 2 \"\n"},
		// A `.` after a number is a zsh float in bssh's grammar, but dash's
		// lexer has read the number as a value and cannot read `.` as an
		// operator: it wants the next operator, or the `)` inside
		// parentheses. Measured with dash 0.5.12.
		{"float after a number", "", "echo $(( 1.5 ))", "bssh: 1: arithmetic expression: expecting EOF: \" 1.5 \"\n"},
		{"float after a number, more after it", "", "echo $(( 1.5 + x ))", "bssh: 1: arithmetic expression: expecting EOF: \" 1.5 + x \"\n"},
		{"float in parentheses", "", "echo $(( (1.5) ))", "bssh: 1: arithmetic expression: expecting ')': \" (1.5) \"\n"},
		{"float after a name", "", "x=3; echo $(( x.5 ))", "bssh: 1: arithmetic expression: expecting EOF: \" x.5 \"\n"},
		// A `(` after a name is a call in bssh's grammar, but dash has read the
		// name as a value and cannot read `(` as an operator: like `.`, it
		// wants the next operator, or the `)` inside parentheses. Measured
		// with dash 0.5.12.
		{"call after a name", "", "echo $(( f(1) ))", "bssh: 1: arithmetic expression: expecting EOF: \" f(1) \"\n"},
		{"call in parentheses", "", "echo $(( ( f(1) ) ))", "bssh: 1: arithmetic expression: expecting ')': \" ( f(1) ) \"\n"},
		{"call after an operator", "", "echo $(( 1 + f(2) ))", "bssh: 1: arithmetic expression: expecting EOF: \" 1 + f(2) \"\n"},
		{"call with a negative argument", "", "echo $(( abs(-5) ))", "bssh: 1: arithmetic expression: expecting EOF: \" abs(-5) \"\n"},
		// A number token dash rejects while reading it: a hex literal
		// with a bad digit is still one token, so dash has read a value
		// and expects an operator after it.
		{"bad hex digit", "", "echo $((0x1g))", "bssh: 1: arithmetic expression: expecting EOF: \"0x1g\"\n"},
		// A number token dash rejects while reading it is where it stops,
		// so a dangling operator after it does not get to say it wants a
		// primary: dash has read a value and wants an operator (or the `)`
		// of its parenthesis) at that point. Measured with dash 0.5.12.
		{"bad octal, then an operator", "", "echo $(( 08 + ))", "bssh: 1: arithmetic expression: expecting EOF: \" 08 + \"\n"},
		{"bad octal, then an operator after a value", "", "echo $(( 1 + 08 + ))", "bssh: 1: arithmetic expression: expecting EOF: \" 1 + 08 + \"\n"},
		{"bad hex digit, then an operator", "", "echo $(( 0x1g + ))", "bssh: 1: arithmetic expression: expecting EOF: \" 0x1g + \"\n"},
		{"bad octal, then an operator in parentheses", "", "echo $(( (08 + ) ))", "bssh: 1: arithmetic expression: expecting ')': \" (08 + ) \"\n"},
		// A quote is a token dash's arithmetic lexer never accepts: it
		// starts no primary, so with no value yet dash wants one, and
		// after a value it wants an operator, worded by the innermost
		// construct. Measured with dash 0.5.12.
		{"quoted word", "", "echo $(( '1' ))", "bssh: 1: arithmetic expression: expecting primary: \" '1' \"\n"},
		{"double-quoted word", "", "echo $(( \"1\" + 2 ))", "bssh: 1: arithmetic expression: expecting primary: \" \"1\" + 2 \"\n"},
		{"quoted word after an operator", "", "echo $(( 1 + '2' ))", "bssh: 1: arithmetic expression: expecting primary: \" 1 + '2' \"\n"},
		{"quoted word in parentheses", "", "echo $(( ( '1' ) ))", "bssh: 1: arithmetic expression: expecting primary: \" ( '1' ) \"\n"},
		{"empty quoted word", "", "echo $(( '' ))", "bssh: 1: arithmetic expression: expecting primary: \" '' \"\n"},
		{"quoted word after a value", "", "echo $(( 1'2' ))", "bssh: 1: arithmetic expression: expecting EOF: \" 1'2' \"\n"},
		{"quoted word after a value in parentheses", "", "echo $(( ( 1'2' ) ))", "bssh: 1: arithmetic expression: expecting ')': \" ( 1'2' ) \"\n"},
		{"quoted word after a value in the true arm", "", "echo $(( 1 ? 2'2' : 3 ))", "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2'2' : 3 \"\n"},
		// An expression held in a variable is parsed at run time, by the
		// expander; its syntax errors are worded as dash words the literal
		// path's (arithword.ParseWord), not with the parser's own message.
		// Measured with dash 0.5.12.
		{"dynamic expression, no operand", "", `x="1 +"; echo $(( $x ))`, "bssh: 1: arithmetic expression: expecting primary: \" 1 + \"\n"},
		{"dynamic expression, no operand tight", "", `x="+"; echo $(( $x ))`, "bssh: 1: arithmetic expression: expecting primary: \" + \"\n"},
		{"dynamic expression, missing colon", "", `x="1 ? 2"; echo $(( $x ))`, "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2 \"\n"},
		// An error inside a `?` arm is worded as what the arm still needs:
		// the `:` after a value, a primary when `++` has none, and the `)`
		// of a parenthesis opened inside the arm. A comma or subscript in
		// the arm leaves dash at that value's level, where it wants the
		// `:` too; one before the `?` leaves it wanting an operator.
		// Measured with dash 0.5.12.
		{"arm assignment", "", "echo $(( 1 ? 2 = 3 : 4 ))", "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2 = 3 : 4 \"\n"},
		{"arm assignment, no colon", "", "echo $(( 1 ? 2 += 3 ))", "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2 += 3 \"\n"},
		{"arm assignment after a comma", "", "echo $(( 1 ? 2 , 3 = 4 : 5 ))", "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2 , 3 = 4 : 5 \"\n"},
		{"arm parenthesis", "", "echo $(( 1 ? (2 = 3) : 4 ))", "bssh: 1: arithmetic expression: expecting ')': \" 1 ? (2 = 3) : 4 \"\n"},
		{"arm inside parentheses", "", "echo $(( (1 ? 2 = 3 : 4) ))", "bssh: 1: arithmetic expression: expecting ':': \" (1 ? 2 = 3 : 4) \"\n"},
		{"subscript before the arm", "", "echo $(( x[1] ? 2 = 3 : 4 ))", "bssh: 1: arithmetic expression: expecting EOF: \" x[1] ? 2 = 3 : 4 \"\n"},
		// A stray `:` after an operator with no operand: dash's est() wants
		// a primary there, wherever the operator is. After a value a stray
		// `:` is no error to est() when it is the arm's own. Measured with
		// dash 0.5.12.
		{"colon after an operator", "", "echo $(( 1 + : 4 ))", "bssh: 1: arithmetic expression: expecting primary: \" 1 + : 4 \"\n"},
		{"colon after increment", "", "echo $(( 1 ? 2 ++ : 4 ))", "bssh: 1: arithmetic expression: expecting primary: \" 1 ? 2 ++ : 4 \"\n"},
		{"colon after a prefix operator", "", "echo $(( ! : 4 ))", "bssh: 1: arithmetic expression: expecting primary: \" ! : 4 \"\n"},
		{"arm comma before a colon", "", "echo $(( 1 ? 2 , 3 ++ : 4 ))", "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2 , 3 ++ : 4 \"\n"},
		{"arm comma at the end", "", "echo $(( 1 ? 2 , 3 ++ ))", "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2 , 3 ++ \"\n"},
		// Junk after a value is an operator dash wanted, or the `)` of the
		// parenthesis it was in; a token that starts no primary with no
		// value yet is the primary it wanted instead.
		{"dynamic expression, junk after a value", "", `x="1 2"; echo $(( $x ))`, "bssh: 1: arithmetic expression: expecting EOF: \" 1 2 \"\n"},
		{"dynamic expression, at sign after a value", "", `x="1 @"; echo $(( $x ))`, "bssh: 1: arithmetic expression: expecting EOF: \" 1 @ \"\n"},
		{"dynamic expression, at sign before a value", "", `x="@ 1"; echo $(( $x ))`, "bssh: 1: arithmetic expression: expecting primary: \" @ 1 \"\n"},
		{"dynamic expression, unclosed parenthesis", "", `x="(1"; echo $(( $x ))`, "bssh: 1: arithmetic expression: expecting ')': \" (1 \"\n"},
		{"dynamic expression, call", "", `x="f(1)"; echo $(( $x ))`, "bssh: 1: arithmetic expression: expecting EOF: \" f(1) \"\n"},
		// A name in expanded text converts too: y="x[1]" with x=abc is
		// dash's Illegal number (while `$x[1]` is `abc[1]`, junk after a
		// number, so the expansion's source text is quoted instead).
		// Measured with dash 0.5.12.
		{"name from a variable, then junk", "", `x=abc; y="x[1]"; echo $(( $y ))`, "bssh: 1: Illegal number: abc\n"},
		// dash parses and evaluates in one descent, so a name is converted
		// as soon as it is read, before the junk after it: a taken arm, or
		// a plain operator, is still Illegal number, while an untaken arm
		// is only parsed. Measured with dash 0.5.12.
		{"name from a variable, then junk after an operand", "", `x=abc; y="1 + x[1]"; echo $(( $y ))`, "bssh: 1: Illegal number: abc\n"},
		{"name from a variable, in a taken and arm", "", `x=abc; y="1 && x[1]"; echo $(( $y ))`, "bssh: 1: Illegal number: abc\n"},
		{"name from a variable, in a taken or arm", "", `x=abc; y="0 || x[1]"; echo $(( $y ))`, "bssh: 1: Illegal number: abc\n"},
		{"name from a variable, in a taken false arm", "", `x=abc; y="0 ? 2 : x[1]"; echo $(( $y ))`, "bssh: 1: Illegal number: abc\n"},
		{"name from a variable, in a paren", "", `x=abc; y="(x[1])"; echo $(( $y ))`, "bssh: 1: Illegal number: abc\n"},
		{"name from a variable, in an untaken arm", "", `x=abc; y="0 && x[1]"; echo $(( $y ))`, "bssh: 1: arithmetic expression: expecting EOF: \" 0 && x[1] \"\n"},
		{"name from a variable, in an untaken true arm", "", `x=abc; y="1 ? 2 : x[1]"; echo $(( $y ))`, "bssh: 1: arithmetic expression: expecting EOF: \" 1 ? 2 : x[1] \"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: tc.script, Command: tc.command,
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

// TestArithmLiteralNameConverts: a name read before an arithmetic parse error
// is converted as dash converts it, in the expression's own text too (not
// only in a value the expander parses at run time). The assignment must have
// run, so each case is a script: dash parses and evaluates in one descent, and
// a name is converted as soon as its primary is read, before the junk after
// it. An untaken arm is only parsed, so it keeps the parse error. Measured
// with dash 0.5.12.
func TestArithmLiteralNameConverts(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	for i, tc := range []struct {
		name, text, want string
	}{
		{"name then junk", "x=abc\necho $(( x[1] ))\n", "Illegal number: abc"},
		{"name then junk after an operand", "x=abc\necho $(( 1 + x[1] ))\n", "Illegal number: abc"},
		{"name then junk in a taken and arm", "x=abc\necho $(( 1 && x[1] ))\n", "Illegal number: abc"},
		{"name then junk in a taken or arm", "x=abc\necho $(( 0 || x[1] ))\n", "Illegal number: abc"},
		{"name then junk in a paren", "x=abc\necho $(( (x[1]) ))\n", "Illegal number: abc"},
		{"untaken and arm", "x=abc\necho $(( 0 && x[1] ))\n", "arithmetic expression: expecting EOF: \" 0 && x[1] \""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := filepath.Join(dir, fmt.Sprintf("name-%d.sh", i))
			if err := os.WriteFile(script, []byte(tc.text), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: script,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			want := script + ": 2: " + tc.want + "\n"
			if got := errOut.String(); got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

// TestArithmPartialEvaluationError: dash parses and evaluates in one
// descent, so an error hit while evaluating the part it read is reported
// before a later parse error: a division by zero, or a read-only assignment
// target. The expression is quoted as dash evaluated it, and a read-only
// target is dash's bare message. Measured with dash 0.5.12.
func TestArithmPartialEvaluationError(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, command, want string }{
		{"division then junk", "echo $(( 1/0 2 ))", "bssh: 1: arithmetic expression: division by zero: \" 1/0 2 \"\n"},
		{"remainder then junk", "echo $(( 1 % 0 2 ))", "bssh: 1: arithmetic expression: division by zero: \" 1 % 0 2 \"\n"},
		{"division in parens then junk", "echo $(( (1/0) 2 ))", "bssh: 1: arithmetic expression: division by zero: \" (1/0) 2 \"\n"},
		{"division then no primary", "echo $(( 1/0 + ))", "bssh: 1: arithmetic expression: division by zero: \" 1/0 + \"\n"},
		{"division in taken true arm", "echo $(( 1 ? 1/0 : 3 4 ))", "bssh: 1: arithmetic expression: division by zero: \" 1 ? 1/0 : 3 4 \"\n"},
		{"readonly then junk", "readonly i=5; echo $(( i = 1 2 ))", "bssh: 1: i: is read only\n"},
		{"readonly compound then junk", "readonly i=5; echo $(( i += 1 2 ))", "bssh: 1: i: is read only\n"},
		{"readonly inner target", "i=5; readonly j=1; echo $(( i = j = 1 2 ))", "bssh: 1: j: is read only\n"},
		// The assignment is not reached when the parser stopped inside the
		// right side: dash reports that parse error, not the read-only name.
		{"readonly then no primary", "readonly i=5; echo $(( i = 1 + ))", "bssh: 1: arithmetic expression: expecting primary: \" i = 1 + \"\n"},
		{"readonly then unclosed paren", "readonly i=5; echo $(( i = (1 2) ))", "bssh: 1: arithmetic expression: expecting ')': \" i = (1 2) \"\n"},
		{"readonly then cut ternary", "readonly i=5; echo $(( i = 1 ? 2 ))", "bssh: 1: arithmetic expression: expecting ':': \" i = 1 ? 2 \"\n"},
		// A division by zero wins over the read-only target.
		{"readonly after division", "readonly i=5; echo $(( i = 1/0 2 ))", "bssh: 1: arithmetic expression: division by zero: \" i = 1/0 2 \"\n"},
		// An arm dash only parses is not evaluated.
		{"division in untaken and arm", "echo $(( 0 && 1/0 2 ))", "bssh: 1: arithmetic expression: expecting EOF: \" 0 && 1/0 2 \"\n"},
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

// TestArithmErrorInDeclAssignmentExits2: an expansion error in a declaration
// assignment (export, readonly, local, also inside a function) exits 2 in a
// script, as dash does, and runs nothing after it. bssh kept 1 for it, the
// code the declaration path set for a non-expansion error. Measured with dash
// 0.5.12: `export y=$(( 1/0 )); echo after` prints the error, exits 2, and
// prints no `after`; the same for a `${x?}` or a nounset error.

func TestArithmErrorInDeclAssignmentExits2(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	for i, tc := range []struct {
		name, text, want string
	}{
		{"export division", "export y=$(( 1/0 ))\n", "arithmetic expression: division by zero: \" 1/0 \""},
		{"readonly division", "readonly y=$(( 1/0 ))\n", "arithmetic expression: division by zero: \" 1/0 \""},
		{"second assignment", "export y=ok z=$(( 1/0 ))\n", "arithmetic expression: division by zero: \" 1/0 \""},
		{"local in a function", "f() { local y=$(( 1/0 )); }\nf\n", "arithmetic expression: division by zero: \" 1/0 \""},
		{"parameter error", "export y=${x?}\n", "x: parameter not set"},
		{"nounset", "set -u; export y=$x\n", "x: parameter not set"},
		{"parse error", "export y=$(( 1 + ))\n", "arithmetic expression: expecting primary: \" 1 + \""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			script := filepath.Join(dir, fmt.Sprintf("decl-%d.sh", i))
			if err := os.WriteFile(script, []byte(tc.text+"echo after\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: script,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if got := out.String(); got != "" {
				t.Errorf("stdout = %q, want nothing: the script is abandoned", got)
			}
			want := script + ": 1: " + tc.want + "\n"
			if got := errOut.String(); got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

// TestArithmOldValueMatchesDash: the old value of a compound assignment or
// an increment is one number to dash, never a name it looks up, and a value
// outside int64 does not wrap. bssh read `abc` as the variable abc (unset is
// 0) and wrapped a too-large number, then overwrote i with the result.
// Measured with dash 0.5.12: every bad value is `Illegal number` and exits 2,
// quoting the value as written, blanks included.
func TestArithmOldValueMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		{"i=abc; echo $(( i += 1 ))", "", "bssh: 1: Illegal number: abc\n", 2},
		{"i=abc; abc=5; echo $(( i += 1 ))", "", "bssh: 1: Illegal number: abc\n", 2},
		{"i=abc; echo $(( ++i ))", "", "bssh: 1: Illegal number: abc\n", 2},
		{`i="1+2"; echo $(( i += 1 ))`, "", "bssh: 1: Illegal number: 1+2\n", 2},
		{`i=" 1+2 "; echo $(( i += 1 ))`, "", "bssh: 1: Illegal number:  1+2 \n", 2},
		{"i=08; echo $(( i += 1 ))", "", "bssh: 1: Illegal number: 08\n", 2},
		{"i=9223372036854775808; echo $(( i += 1 ))", "", "bssh: 1: Illegal number: 9223372036854775808\n", 2},
		{"i=0x8000000000000000; echo $(( i += 1 ))", "", "bssh: 1: Illegal number: 0x8000000000000000\n", 2},
		// An expansion error in an assignment is reported once, as dash
		// does: the abandoned assignment adds no second line.
		{`x="1/0"; y=$(( x ))`, "", "bssh: 1: Illegal number: 1/0\n", 2},
		// A number dash reads: blanks, octal, binary, an empty value (0),
		// and the extreme negative value.
		{`i=" 5 "; echo $(( i += 1 ))`, "6\n", "", 0},
		{"i=010; echo $(( i += 1 ))", "9\n", "", 0},
		{"i=0b101; echo $(( i += 1 ))", "6\n", "", 0},
		{"i=; echo $(( i += 1 ))", "1\n", "", 0},
		{`i="-9223372036854775808"; echo $(( i += 1 ))`, "-9223372036854775807\n", "", 0},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			var status ExitStatus
			switch {
			case tc.code == 0:
				if err != nil {
					t.Fatalf("shell = %v, want nil", err)
				}
			case !errors.As(err, &status) || status.ExitCode() != tc.code:
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestArithmParseErrorMatchesDash: a syntax error inside $(( )) is worded
// as dash words it, with the expression as written and the script's name,
// and exits 2, as dash does for `echo $(( 1 + ))`:
// `arithmetic expression: expecting primary: " 1 + "`. dash's word names
// what its grammar expected at the error: a value it has read makes it
// expect an operator, a token that starts no primary makes it expect one,
// `?` without `:` makes it expect the `:`, and inside parentheses it
// expects `)` where it would expect EOF outside. An expansion that is not
// closed is `Syntax error: Missing '))'`.
func TestArithmParseErrorMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command string
		joined        int
		want          string
	}{
		{"no operand", "echo $(( 1 + ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" 1 + \"\n"},
		{"no operand, tight", "echo $((1+))", 0, "bssh: 1: arithmetic expression: expecting primary: \"1+\"\n"},
		{"junk after a value", "echo $(( 1 # 2 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 # 2 \"\n"},
		// BASE#DIGITS is not a number in dash: it reads `2` and then the
		// junk `#101`, so the word is the same as for `1 # 2`. Bash's
		// 2#101 extension evaluated it before; measured with dash 0.5.12
		// and 0.5.13.5 (alpine), which agree.
		{"base literal", "echo $(( 2#101 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 2#101 \"\n"},
		{"base literal in parentheses", "echo $(( (2#101) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (2#101) \"\n"},
		{"base literal in the true arm", "echo $(( 1 ? 2#101 : 2 ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2#101 : 2 \"\n"},
		{"another value", "echo $(( 1 2 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 2 \"\n"},
		{"unexpected word", "echo $(( 1 @ ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 @ \"\n"},
		{"extra paren", "echo $(( 1 ) 2 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 ) 2 \"\n"},
		{"missing colon", "echo $(( 1 ? 2 ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2 \"\n"},
		{"missing false arm", "echo $(( 1 ? 2 : ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" 1 ? 2 : \"\n"},
		{"assign to a number", "echo $(( 1 = 2 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 = 2 \"\n"},
		{"assign with no right side", "echo $(( a = ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" a = \"\n"},
		{"comma before a value", "echo $(( , 1 ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" , 1 \"\n"},
		{"unary with no operand", "echo $(( ! ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" ! \"\n"},
		{"stray bracket", "echo $(( a[ ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" a[ \"\n"},
		{"inside parentheses", "echo $(( (1 2) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 2) \"\n"},
		{"junk inside parentheses", "echo $(( (1 # 2) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 # 2) \"\n"},
		// An error inside a parenthesis: dash words it against the `)`,
		// which its grammar is then waiting for, or the primary it
		// wanted in there. Measured with dash 0.5.12.
		{"missing operand in parentheses", "echo $(( (1 +) ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" (1 +) \"\n"},
		{"missing assign right side in parentheses", "echo $(( (1 =) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 =) \"\n"},
		{"missing comma right side in parentheses", "echo $(( (1,) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1,) \"\n"},
		// A comma or a subscript before the error: dash's grammar has no
		// comma operator and reads `a[...]` as one token, so it has read a
		// value and wants an operator. Measured with dash 0.5.12.
		{"comma with no right side", "echo $(( 1 , ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 , \"\n"},
		{"subscript then operator", "echo $(( x[1] + ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" x[1] + \"\n"},
		{"open subscript at EOF", "echo $(( a[ ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" a[ \"\n"},
		// A comma or subscript read as a value does not make dash wait for
		// the `)` of a parenthesis opened after it: dash's est() is still
		// at its top level there and wants the next operator (`EOF`).
		// Measured with dash 0.5.12.
		{"comma then an error in parentheses", "echo $(( 1 , (2 +) ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 , (2 +) \"\n"},
		{"subscript then an error in parentheses", "echo $(( x[1] + (2 +) ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" x[1] + (2 +) \"\n"},
		// A missing `:` after a `?` whose condition was a value read by a
		// comma or a subscript: dash wants the next operator at that
		// value's level, not the `:` (`x[1] ? 2`), and the `)` inside a
		// parenthesis (`(x[1] ? 2)`). Measured with dash 0.5.12.
		{"missing colon after a subscript", "echo $(( x[1] ? 2 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" x[1] ? 2 \"\n"},
		{"missing colon after a comma", "echo $(( 1 , 2 ? 3 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 , 2 ? 3 \"\n"},
		{"missing colon after a subscript in parentheses", "echo $(( (x[1] ? 2) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (x[1] ? 2) \"\n"},
		// A subscript INSIDE the true arm is read at the arm's level, so
		// dash still wants the `:` there, not the next operator.
		// Measured with dash 0.5.12.
		{"missing colon after a subscript in the arm", "echo $(( 1 ? x[1] : 4 ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" 1 ? x[1] : 4 \"\n"},
		{"missing colon after a subscript in the arm, parenthesized", "echo $(( (1 ? x[1] : 4) ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" (1 ? x[1] : 4) \"\n"},
		// A subscript in an outer arm before an inner `?`: the error is at
		// the outer `?`, and the first `:` in the expression belongs to
		// the inner ternary, so the word must not be read there.
		// Measured with dash 0.5.12.
		{"nested ternary after a subscript", "echo $(( 1 ? y[1] ? 3 : 4 : 5 ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" 1 ? y[1] ? 3 : 4 : 5 \"\n"},
		{"nested ternary after a subscript, parenthesized", "echo $(( (1 ? y[1] ? 3 : 4 : 5) ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" (1 ? y[1] ? 3 : 4 : 5) \"\n"},
		// A comma or subscript before the error, with a `(` closed after
		// it: dash's est() stays at that value's level, so a token it
		// cannot read as an operator wants the `)` of the parenthesis
		// that level sits in (`(1 , 2) @`), or the next operator at top
		// level (`x[1] ++`). Measured with dash 0.5.12.
		{"invalid operator after a closed comma parenthesis", "echo $(( (1 , 2) @ ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 , 2) @ \"\n"},
		{"invalid operator after a subscript parenthesis", "echo $(( (x[1]) @ ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (x[1]) @ \"\n"},
		{"assign after a comma in parentheses", "echo $(( (1 , = ) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 , = ) \"\n"},
		{"increment with no name after a comma", "echo $(( 1 , ++ ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 , ++ \"\n"},
		// A comma is no operator in dash: it stops there, and the error is
		// worded by the innermost construct still waiting for something --
		// a `)` in parentheses, the `:` after a true arm, else the end of
		// the expression. The left side is evaluated first, so its own error
		// wins. Measured with dash 0.5.12.
		{"comma at top level", "echo $(( 1 , 2 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 , 2 \"\n"},
		{"comma in parentheses", "echo $(( (1 , 2) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 , 2) \"\n"},
		{"comma in the true arm", "echo $(( 1 ? 2 , 3 : 4 ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 2 , 3 : 4 \"\n"},
		{"comma after a ternary", "echo $(( 1 ? 2 : 3 , 4 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 ? 2 : 3 , 4 \"\n"},
		{"left side error before a comma", "echo $(( 1/0 , 2 ))", 0, "bssh: 1: arithmetic expression: division by zero: \" 1/0 , 2 \"\n"},
		// A bare `[` where a value could start reads no subscript, so dash
		// wants a primary wherever it stands, parentheses or not.
		{"bare bracket after an operator", "echo $(( 1 + [ ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" 1 + [ \"\n"},
		{"bare bracket in parentheses", "echo $(( (1 + [) ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" (1 + [) \"\n"},
		// An eval-time error inside parentheses: dash's grammar waits for
		// the `)` there, whatever the failing token.
		{"bad number in parentheses", "echo $(( (08) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (08) \"\n"},
		{"bad hex in parentheses", "echo $(( ( 0x ) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" ( 0x ) \"\n"},
		{"junk after a name in parentheses", "echo $(( (x@) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (x@) \"\n"},
		{"bad subscript in parentheses", "echo $(( (a[08]) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (a[08]) \"\n"},
		{"double parenthesized number", "echo $(( ((08)) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" ((08)) \"\n"},
		// A comma or subscript read a value before the bad token: dash's
		// est() is at that level, not the parenthesis opened since, so a
		// number it cannot finish tokenizing words there (`$(( 1 , (08) ))`
		// is EOF, `$(( (1 , 2) 08 ))` is `)`). Measured with dash 0.5.12.
		{"bad number after a comma in parentheses", "echo $(( 1 , (08) ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 , (08) \"\n"},
		{"bad number after a subscript in parentheses", "echo $(( x[1] + (08) ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" x[1] + (08) \"\n"},
		{"bad number after a closed comma parenthesis", "echo $(( (1 , 2) 08 ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 , 2) 08 \"\n"},
		// ... and est() decides the word even for a token right after a
		// bare `(`, for `=` and `:`, which without a comma or subscript
		// want a primary (` ( = ) `, ` ( : ) `). Measured with dash 0.5.12.
		{"assign after a comma in a parenthesis", "echo $(( 1 , ( = ) ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 , ( = ) \"\n"},
		{"colon after a comma in a parenthesis", "echo $(( 1 , ( : ) ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 , ( : ) \"\n"},
		{"assign after a comma at its level", "echo $(( (1 , (=)) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 , (=)) \"\n"},
		{"colon after a comma at its level", "echo $(( (1 , (:)) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 , (:)) \"\n"},
		{"assign after a subscript in a parenthesis", "echo $(( x[1] + ( = ) ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" x[1] + ( = ) \"\n"},
		{"missing question after a comma", "echo $(( 1 , 2 : 3 ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" 1 , 2 : 3 \"\n"},
		// A colon where no `?` opened a ternary: dash has read a value and
		// wants the `)`.
		{"stray colon in parentheses", "echo $(( (1 : 2) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (1 : 2) \"\n"},
		// A bad number token in the true arm of a `?:`: dash checks for the
		// `:` before it looks at what follows the value, so the word is the
		// `:` even though the token starts a primary (`$(( 1 ? 08 : 2 ))`).
		// A subscript read first keeps est()'s word instead. Measured with
		// dash 0.5.12.
		{"bad number in the true arm", "echo $(( 1 ? 08 : 2 ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 08 : 2 \"\n"},
		{"bad number after an operator in the true arm", "echo $(( 1 ? 1 + 08 : 2 ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" 1 ? 1 + 08 : 2 \"\n"},
		{"bad number in the true arm in parentheses", "echo $(( (1 ? 08 : 2) ))", 0, "bssh: 1: arithmetic expression: expecting ':': \" (1 ? 08 : 2) \"\n"},
		// A bare parenthesis before the token: dash has read no primary
		// yet, so it wants one, not the `)`. Measured with dash 0.5.12.
		{"bare parenthesis before a colon", "echo $(( ( : ) ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" ( : ) \"\n"},
		{"bare parenthesis before a colon and a value", "echo $(( ( : 1) ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" ( : 1) \"\n"},
		// This one already held: the operator follows a bare `(`.
		{"bare parenthesis before an assignment", "echo $(( ( = ) ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" ( = ) \"\n"},
		// A token that can start no primary right after the `(`: dash has
		// read no value there, so it wants a primary, not the `)`.
		// Measured with dash 0.5.12.
		{"no primary before a value in parentheses", "echo $(( ( @ 1 ) ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" ( @ 1 ) \"\n"},
		{"no primary before a value, tight", "echo $(( (@ 1) ))", 0, "bssh: 1: arithmetic expression: expecting primary: \" (@ 1) \"\n"},
		// ... but a value already read leaves dash waiting for the `)`.
		{"junk after a value in parentheses", "echo $(( ( 1 @ ) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" ( 1 @ ) \"\n"},
		// A `)` closing a bracket that was never closed: dash has read a
		// value (the subscript) and, inside a parenthesis, wants its `)`.
		{"unclosed subscript in parentheses", "echo $(( (a[1) ))", 0, "bssh: 1: arithmetic expression: expecting ')': \" (a[1) \"\n"},
		{"unclosed subscript outside parentheses", "echo $(( a[1) ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" a[1) \"\n"},
		// A `)` with no bracket involved is a token after a value, not a
		// mismatched `[`: dash had read the parenthesized value and
		// wants an operator, even though its `(` was open.
		{"extra close parenthesis", "echo $(( (1)) ))", 0, "bssh: 1: arithmetic expression: expecting EOF: \" (1)) \"\n"},
		// dash reports these as a plain syntax error, not an arithmetic
		// expression error: the parenthesis or the expansion never closes.
		{"unclosed parentheses", "echo $(( ( 1 ))", 0, "bssh: 1: Syntax error: Missing '))'\n"},
		{"unclosed expansion", "echo $(( 1 + 2", 0, "bssh: 1: Syntax error: Missing '))'\n"},
		// The expansion opened right after the command word: the span
		// must not read before the `$`.
		{"unclosed right after the word", "echo $((", 0, "bssh: 1: Syntax error: Missing '))'\n"},
		{"unclosed assignment", "x=$((", 0, "bssh: 1: Syntax error: Missing '))'\n"},
		// dash names the line one past the last input line for a missing
		// "))": it reads to the end of the input, so trailing lines and a
		// final line without a newline count. Measured with dash 0.5.12:
		// `printf 'echo $(( (1))\n' | dash` says 2, two trailing lines 4.
		{"unclosed with a trailing line", "echo hi\necho $(( (1))\necho after", 0, "bssh: 3: Syntax error: Missing '))'\n"},
		{"unclosed with two trailing newlines", "echo $(( (1))\n\n", 0, "bssh: 3: Syntax error: Missing '))'\n"},
		{"unclosed after a leading line", "echo hi\necho $(( (1))", 0, "bssh: 2: Syntax error: Missing '))'\n"},
		// A parse error outside an arithmetic expansion gets dash's prefix too:
		// `bssh: LINE: `, with the parser's own text (no column; dash run as
		// `dash -c` names itself, bssh is bssh). At the end of the input dash
		// names what it was waiting for. Measured with dash 0.5.12:
		// `if true; then` is `1: Syntax error: end of file unexpected
		// (expecting "fi")`.
		{"outside arithmetic", "if true; then", 0, "bssh: 1: Syntax error: end of file unexpected (expecting \"fi\")\n"},
		// A word where a function's "(" wants its ")": dash words it as a
		// syntax error naming the word, not the paren. Measured with dash
		// 0.5.12: `foo ( a )` and `test ( 1` both say
		// `Syntax error: word unexpected (expecting ")")`.
		{"word in function parens", "foo ( a )", 0, "bssh: 1: Syntax error: word unexpected (expecting \")\")\n"},
		{"test paren", "test ( 1", 0, "bssh: 1: Syntax error: word unexpected (expecting \")\")\n"},
		// An operator, a redirect or the end of the input is named as dash
		// names it.
		{"operator in function parens", "foo ( ; )", 0, "bssh: 1: Syntax error: \";\" unexpected (expecting \")\")\n"},
		{"redirect in function parens", "foo ( >f )", 0, "bssh: 1: Syntax error: redirection unexpected (expecting \")\")\n"},
		{"empty function parens", "foo ( )", 0, "bssh: 1: Syntax error: end of file unexpected\n"},
		// A paren where a command word is expected words it as dash's
		// grammar does: unexpected, naming what is open. Measured with
		// dash 0.5.12: `echo a )`, `echo a ( b`.
		{"close paren after a word", "echo a )", 0, "bssh: 1: Syntax error: \")\" unexpected\n"},
		// A token error names the line it is on, not the next blank one:
		// measured with dash 0.5.12, `echo hi\nif true; then :\necho done )\n`
		// is `3: Syntax error: ")" unexpected (expecting "fi")`.
		{"close paren on the third line", "echo hi\nif true; then :\necho done )\n", 0, "bssh: 3: Syntax error: \")\" unexpected (expecting \"fi\")\n"},
		{"open paren after a word", "echo a ( b", 0, "bssh: 1: Syntax error: \"(\" unexpected\n"},
		// A COMMAND line joined from several words still says how to pass
		// it whole, as it does for any other parse error.
		{"joined words", "echo $(( 1 + ))", 3, "bssh: 1: arithmetic expression: expecting primary: \" 1 + \"\nquote the whole line: bssh home 'sh -c \"...\"'\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command, JoinedArgs: tc.joined,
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

// TestAtEOF: only a message found at the end of the input is named on the
// last line; a token error keeps its own line. dash names the line of the
// token it read, and for an error at EOF it has read every line.
func TestAtEOF(t *testing.T) {
	for text, want := range map[string]bool{
		`Syntax error: end of file unexpected`:                  true,
		`Syntax error: end of file unexpected (expecting "fi")`: true,
		`Syntax error: Unterminated quoted string`:              true,
		`Syntax error: EOF in backquote substitution`:           true,
		`Syntax error: ")" unexpected`:                          false,
		`Syntax error: newline unexpected`:                      false,
		`Syntax error: Missing '))'`:                            false,
	} {
		if got := atEOF(text); got != want {
			t.Errorf("atEOF(%q) = %v, want %v", text, got, want)
		}
	}
}

// TestArithmParsesUntakenArm: dash parses the whole arithmetic expression
// before it evaluates any of it, so a syntax error in the arm it does not
// take is still an error (exit 2), while a runtime error there (`1/0`) is
// not. Before the fix bssh short-circuited first and never parsed the arm:
// `$(( 0 && @ ))` printed 0. Words there are still expanded (`0 && $(echo
// @)` is an error, `${x:=5}` assigns) but a variable's value is not (`0 &&
// y` with y=1+2 is 0, `0 && $y` is an error). Measured with dash 0.5.12.
func TestArithmParsesUntakenArm(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command string
		code          int
		want          string
	}{
		{"untaken && arm, no primary", "echo $(( 0 && @ ))", 2, "bssh: 1: arithmetic expression: expecting primary: \" 0 && @ \"\n"},
		{"untaken || arm, no primary", "echo $(( 1 || @ ))", 2, "bssh: 1: arithmetic expression: expecting primary: \" 1 || @ \"\n"},
		// A subscript read in an arm leaves est() at its level, as everywhere
		// else; a standalone `x[1]` is still a separate, older divergence.
		// The error quotes the expression as dash evaluated it (expansions
		// replaced), so only the parse and the wording are pinned here.
		{"untaken false arm, no primary", "echo $(( 1 ? 1 : @ ))", 2, "bssh: 1: arithmetic expression: expecting primary: \" 1 ? 1 : @ \"\n"},
		{"untaken arm, incomplete operand", "echo $(( 0 && 1 + ))", 2, "bssh: 1: arithmetic expression: expecting primary: \" 0 && 1 + \"\n"},
		{"untaken arm, assignment without parens", "echo $(( 0 && x+=1 ))", 2, "bssh: 1: arithmetic expression: expecting EOF: \" 0 && x+=1 \"\n"},
		// Words are expanded in the untaken arm, as dash's lexer does.
		{"untaken arm, command substitution is expanded", "echo $(( 0 && $(echo @) ))", 2, "bssh: 1: arithmetic expression: expecting primary: \" 0 && @ \"\n"},
		// ...but the expanded expression is not evaluated: no division.
		{"untaken arm, division is not evaluated", "echo $(( 0 && 1/0 ))", 0, "0\n"},
		{"untaken arm, overflow is not evaluated", "echo $(( 0 && 9223372036854775808 ))", 0, "0\n"},
		// A variable's value is not expanded into an expression there.
		{"untaken arm, a name is not expanded", "y=1+2; echo $(( 0 && y ))", 0, "0\n"},
		{"untaken arm, an expanded value is parsed", "y=@; echo $(( 0 && $y ))", 2, "bssh: 1: arithmetic expression: expecting primary: \" 0 && @ \"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if tc.code == 0 {
				if err != nil {
					t.Fatalf("shell = %v, want success", err)
				}
			} else if !errors.As(err, &status) || status.ExitCode() != tc.code {
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if got := out.String() + errOut.String(); got != tc.want {
				t.Errorf("output = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestEvalAndDotParseErrorMatchDash: a parse error in an eval string or a
// sourced file is worded as dash words it, with no column, and the line is
// the one inside the eval string: `SCRIPT: LINE: eval: Syntax error: ...`.
// A sourced file's error names the file, not the builtin, and exits 2
// (bssh said `source: FILE:L:C: ...` and exited 1). Measured with dash
// 0.5.12.
func TestEvalAndDotParseErrorMatchDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	inc := filepath.Join(dir, "inc.sh")
	if err := os.WriteFile(inc, []byte("if\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, command, want string
		code                int
	}{
		{
			"eval one line", `eval "if"`,
			"bssh: 1: eval: Syntax error: end of file unexpected (expecting \"then\")\n", 2,
		},
		{
			"eval names its own line", `eval 'echo a
if'`,
			"bssh: 2: eval: Syntax error: end of file unexpected (expecting \"then\")\n", 2,
		},
		{
			"eval after a line keeps its own", "echo q\neval \"if\"",
			"bssh: 1: eval: Syntax error: end of file unexpected (expecting \"then\")\n", 2,
		},
		{
			"dot names the file", ". " + inc,
			"bssh: 1: " + inc + ": Syntax error: end of file unexpected (expecting \"then\")\n", 2,
		},
		{
			"dot after a line", "echo q\n. " + inc,
			"bssh: 2: " + inc + ": Syntax error: end of file unexpected (expecting \"then\")\n", 2,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != tc.code {
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if got := errOut.String(); got != tc.want {
				t.Errorf("stderr = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestNumericTestOperand: `[ 1 -eq x ]` says "[: Illegal number: x" and fails
// with status 2, as sh does, but does not abandon the line or exit the
// shell; sh prints only the first bad operand of one expression. [[ ]]
// keeps its own silent, lenient comparison.
func TestNumericTestOperand(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		{"[ 1 -eq x ]; echo after", "after\n", "bssh: 1: [: Illegal number: x\n", 0},
		{"[ 1 -eq x ] && echo and", "", "bssh: 1: [: Illegal number: x\n", 2},
		{"[ 1 -eq x ] || echo or", "or\n", "bssh: 1: [: Illegal number: x\n", 0},
		{"if [ 1 -eq x ]; then :; fi; echo rc=$?", "rc=0\n", "bssh: 1: [: Illegal number: x\n", 0},
		{"f() { [ 1 -eq x ]; }; f; echo rc=$?", "rc=2\n", "bssh: 1: [: Illegal number: x\n", 0},
		{"( [ 1 -eq x ]; echo in-sub )", "in-sub\n", "bssh: 1: [: Illegal number: x\n", 0},
		{"[ 1 -eq x -a 1 -eq y ]; echo rc=$?", "rc=2\n", "bssh: 1: [: Illegal number: x\n", 0},
		{"[ 1 -eq 1 -o 1 -eq x ]; echo rc=$?", "rc=2\n", "bssh: 1: [: Illegal number: x\n", 0},
		{"[ 1 -eq \" 2\" ]; echo rc=$?", "rc=1\n", "", 0},
		{"[ 1 -eq +2 ]; echo rc=$?", "rc=1\n", "", 0},
		{"[ 99999999999999999999 -eq 1 ]; echo rc=$?", "rc=2\n", "bssh: 1: [: Illegal number: 99999999999999999999\n", 0},
		{"test 1 -eq x; echo rc=$?", "rc=2\n", "bssh: 1: test: Illegal number: x\n", 0},
		{"[[ 1 -eq x ]]; echo rc=$?", "rc=1\n", "", 0},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if tc.code != 0 {
				if !errors.As(err, &status) || status.ExitCode() != tc.code {
					t.Fatalf("shell = %v, want exit status %d", err, tc.code)
				}
			} else if err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestKillList: kill -l names every signal Linux has, not only the ones with
// a trap: RTMIN+n and RTMAX-n in the real-time range, the 128+n form of a
// signal death, and the number itself for 16, 32 and 33, which have no name.
// An invalid number fails the list with 2, as sh does.
func TestKillList(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		// Like dash, -l lists only its first operand.
		{"kill -l 143", "TERM\n", "", 0},
		{"kill -l 1 15", "HUP\n", "", 0},
		{"kill -l 16; kill -l 32; kill -l 33", "16\n32\n33\n", "", 0},
		{"kill -l 34; kill -l 40; kill -l 49; kill -l 50; kill -l 63; kill -l 64", "RTMIN\nRTMIN+6\nRTMIN+15\nRTMAX-14\nRTMAX-1\nRTMAX\n", "", 0},
		// An invalid number fails the list with 2 but is not fatal: the line
		// after it runs, and the script's status is the last command's.
		{"kill -l 0; echo after", "after\n", "bssh: 1: kill: invalid signal number or exit status: 0\n", 0},
		{"kill -l 128; echo after", "after\n", "bssh: 1: kill: invalid signal number or exit status: 128\n", 0},
		{"kill -l 193; echo after", "after\n", "bssh: 1: kill: invalid signal number or exit status: 193\n", 0},
		{"kill -l TERM; echo after", "after\n", "bssh: 1: kill: Illegal number: TERM\n", 0},
		{"kill -l 193", "", "bssh: 1: kill: invalid signal number or exit status: 193\n", 2},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if tc.code != 0 {
				if !errors.As(err, &status) || status.ExitCode() != tc.code {
					t.Fatalf("shell = %v, want exit status %d", err, tc.code)
				}
			} else if err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestTrapRealTimeSignal: a trap on a real-time signal is legal (parseSignal
// takes up to rtMax) and runs when the signal arrives. Naming it used to index
// signalNames, which ends at 31, and panicked on RTMIN (34): the name comes
// from signalName, which covers the real-time range.
func TestTrapRealTimeSignal(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, command, out string }{
		{"RTMIN", `trap 'echo t' RTMIN; kill -s RTMIN $$; echo after`, "t\nafter\n"},
		{"RTMAX", `trap 'echo t' RTMAX; kill -s RTMAX $$; echo after`, "t\nafter\n"},
		{"number", `trap 'echo t' 40; kill -s 40 $$; echo after`, "t\nafter\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v (stderr %q), want nil", err, errOut.String())
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// TestCommandV: command -v and -V know the shell's own words. A keyword is
// named before any builtin or path, -V says when a builtin is special, and
// -v prints just the name. A missing name is sh's: the message on stdout and
// status 127 (bash prints it on stderr and exits 1).
func TestCommandV(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		{"command -V if", "if is a shell keyword\n", "", 0},
		{"command -v if", "if\n", "", 0},
		{"command -V !", "! is a shell keyword\n", "", 0},
		{"command -V {", "{ is a shell keyword\n", "", 0},
		{"command -V set", "set is a special shell builtin\n", "", 0},
		{"command -V trap", "trap is a special shell builtin\n", "", 0},
		{"command -V cd", "cd is a shell builtin\n", "", 0},
		{"command -v set", "set\n", "", 0},
		{"command -V nosuch_xyz", "nosuch_xyz: not found\n", "", 127},
		// Only the first name is described, as dash does; bssh used to
		// print each one and stop at a later miss.
		{"command -v echo cd", "echo\n", "", 0},
		{"command -v if nosuch echo", "if\n", "", 0},
		{"command -V echo cd", "echo is a shell builtin\n", "", 0},
		{"command -v nosuch echo", "", "", 127},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if tc.code != 0 {
				if !errors.As(err, &status) || status.ExitCode() != tc.code {
					t.Fatalf("shell = %v, want exit status %d", err, tc.code)
				}
			} else if err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestType: type follows dash, the reference sh, which has no options at
// all: -p, -t or -9 is just a name to describe. A name it cannot find is
// "not found" on stdout and the run ends 127, but the later names are still
// described. bash would read -p/-t/-a as options instead.
func TestType(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		{"type echo", "echo is a shell builtin\n", "", 0},
		{"type if", "if is a shell keyword\n", "", 0},
		{"type set", "set is a special shell builtin\n", "", 0},
		{"type /bin/echo", "/bin/echo is /bin/echo\n", "", 0},
		{"type nosuch_xyz", "nosuch_xyz: not found\n", "", 127},
		{"type nosuch_xyz; echo after", "nosuch_xyz: not found\nafter\n", "", 0},
		{"type echo nosuch_xyz if", "echo is a shell builtin\nnosuch_xyz: not found\nif is a shell keyword\n", "", 127},
		// No options: each flag is looked up as a name.
		{"type -p echo", "-p: not found\necho is a shell builtin\n", "", 127},
		{"type -t echo", "-t: not found\necho is a shell builtin\n", "", 127},
		{"type -a echo", "-a: not found\necho is a shell builtin\n", "", 127},
		{"type -9 x", "-9: not found\nx: not found\n", "", 127},
		{"type", "", "", 0},
		// An alias, when aliases are expanded, is named before a function
		// or a builtin of the same name.
		{"alias ll=ls; type ll", "ll is an alias for ls\n", "", 0},
		{"f() { :; }; type f", "f is a shell function\n", "", 0},
		{"alias echo=ls; type echo", "echo is an alias for ls\n", "", 0},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if tc.code != 0 {
				if !errors.As(err, &status) || status.ExitCode() != tc.code {
					t.Fatalf("shell = %v, want exit status %d", err, tc.code)
				}
			} else if err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestKillNoSuchJob: a job spec that names no job follows dash, the reference
// sh: a %job is a usage error with status 2, a bare pid which cannot be
// signalled is a plain failure (1, "No such process" and a blank line), and
// either way the next line runs. dash names the missing current or previous
// job ("No current job" for %%, %+, % and %;) rather than echoing the spec,
// and bssh echoed "No such job: %%" instead.
func TestKillNoSuchJob(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		{"kill %99", "", "bssh: 1: kill: No such job: %99\n", 2},
		{"kill %99; echo rc=$?", "rc=2\n", "bssh: 1: kill: No such job: %99\n", 0},
		{"kill %%", "", "bssh: 1: kill: No current job\n", 2},
		{"kill %+", "", "bssh: 1: kill: No current job\n", 2},
		{"kill %-", "", "bssh: 1: kill: No previous job\n", 2},
		{"wait %%; echo rc=$?", "rc=2\n", "bssh: 1: wait: No current job\n", 0},
		{"kill 999999; echo rc=$?", "rc=1\n", "bssh: 1: kill: No such process\n\n", 0},
		// Like dash, a %name is not a command prefix: only %N, %%, %+ and
		// %- name a job. Before, %sle killed the sleep job and two matches
		// said "ambiguous job spec".
		{"sleep 5 & kill %sleep; echo rc=$?", "rc=2\n", "bssh: 1: kill: No such job: %sleep\n", 0},
		{"sleep 5 & wait %sleep; echo rc=$?", "rc=2\n", "bssh: 1: wait: No such job: %sleep\n", 0},
		// A subshell job, so no program writes to the test's buffers
		// after the shell returns.
		{"(exit 0) & kill %e; echo rc=$?", "rc=2\n", "bssh: 1: kill: No such job: %e\n", 0},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if tc.code != 0 {
				if !errors.As(err, &status) || status.ExitCode() != tc.code {
					t.Fatalf("shell = %v, want exit status %d", err, tc.code)
				}
			} else if err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestKillOptions: kill reads its options letter by letter and its messages
// follow dash, the reference sh. A signal word (-9, -TERM) ends the options,
// so every later argument is an operand and `kill -9 -15 999999` reports the
// pid failure twice, once per signal. -s may appear after -l (it is then
// only its signal), but -l with both a -s and an operand is a usage error. A
// bare letter after - is "Illegal option -Z", a named signal is case-
// insensitive, and a signal number above 64 is "invalid signal number or
// name". Before, -9 swallowed the rest as a number, -TERM was a bad signal,
// and the messages were bssh's own.
func TestKillOptions(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	usage := "bssh: 1: kill: Usage: kill [-s sigspec | -signum | -sigspec] [pid | job]... or\nkill -l [exitstatus]\n"
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		// A signal word ends the options; the rest are operands.
		{"kill -9 -15 999999", "", "bssh: 1: kill: No such process\n\nbssh: 1: kill: No such process\n\n", 1},
		{"kill -999999", "", "bssh: 1: kill: Illegal option -9\n", 2},
		{"kill -Z 1", "", "bssh: 1: kill: Illegal option -Z\n", 2},
		{"kill -TERM -l", "", "bssh: 1: kill: Illegal number: l\n", 2},
		{"kill -9 -l", "", "bssh: 1: kill: Illegal number: l\n", 2},
		// -l after -s lists every signal; -s after -l is only its signal.
		{"kill -l -s 15 | head -2", "0\nHUP\n", "", 0},
		{"kill -l -15", "", "bssh: 1: kill: Illegal option -1\n", 2},
		{"kill -lTERM", "", "bssh: 1: kill: Illegal option -T\n", 2},
		{"kill -s TERM -l 9", "", usage, 2},
		{"kill -l -s TERM 9", "", usage, 2},
		// -s takes the rest of its word, or the next argument.
		{"kill -sl 15", "", "bssh: 1: kill: invalid signal number or name: l\n", 2},
		{"kill -s 65 1", "", "bssh: 1: kill: invalid signal number or name: 65\n", 2},
		{"kill -s", "", "bssh: 1: kill: No arg for -s option\n", 2},
		{"kill -n 15 1", "", "bssh: 1: kill: Illegal option -n\n", 2},
		// A name is case-insensitive, and only the first operand of -l is
		// listed.
		{"kill -term 999999", "", "bssh: 1: kill: No such process\n\n", 1},
		{"kill -s Term 999999", "", "bssh: 1: kill: No such process\n\n", 1},
		{"kill -l 1 15", "HUP\n", "", 0},
		{"kill -l abc", "", "bssh: 1: kill: Illegal number: abc\n", 2},
		{"kill", "", usage, 2},
		// $! of a background job is a job id like g1, not a number:
		// kill resolves it as a job, as it did before kill read
		// options, and dash kills the real pid.
		{"sleep 5 & p=$!; kill -0 $p; echo zero=$?; kill $p; echo term=$?; wait $p; echo gone=$?", "zero=0\nterm=0\ngone=143\n", "", 0},
		// kill %N: measured against dash 0.5.12, dash's table gives %N the
		// pid of the shell that started the job, not the job's own pid, so
		// killing a live job by %N fails with "No such process" (1) while
		// $! kills it, and the job is still there for wait %1. bssh kills
		// the job itself (job=0), which bash does; see breaker's wall.
		{"sleep 5 & kill %1; echo job=$?; wait %1; echo gone=$?", "job=0\ngone=143\n", "", 0},
		// A finished, un-waited job is gone: like dash, every signal
		// to it fails with 1, CHLD and -0 included, not only TERM. A
		// subshell job, not an external one, so no program writes to
		// the test's buffers after the shell returns.
		{"(exit 0) & p=$!; sleep 1; kill $p; echo term=$?; kill -CHLD $p; echo chld=$?; kill -0 $p; echo zero=$?; wait 2>/dev/null", "term=1\nchld=1\nzero=1\n", "bssh: 1: kill: (g1) - No such process\n\nbssh: 1: kill: (g1) - No such process\n\nbssh: 1: kill: (g1) - No such process\n\n", 0},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if tc.code != 0 {
				if !errors.As(err, &status) || status.ExitCode() != tc.code {
					t.Fatalf("shell = %v, want exit status %d", err, tc.code)
				}
			} else if err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestWaitNoSuchJob: `wait %job` follows sh. A %job that names no job says
// "No such job" and is a usage error, status 2, and the remaining arguments
// are not waited for, as dash stops there. A waited job stays waitable by
// name. Before, the bad job returned 127 as if it were a pid, the other
// arguments were still waited for, and a second wait %1 said "No such job".
func TestWaitNoSuchJob(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
	}{
		{"wait %99; echo rc=$?", "rc=2\n", "bssh: 1: wait: No such job: %99\n"},
		// A pid that is not a child is silent, as in dash, and 127.
		{"wait %99; wait 999999; echo rc=$?", "rc=127\n", "bssh: 1: wait: No such job: %99\n"},
		// dash stops at the bad job: the good one is not waited for here.
		{"(exit 3) & wait %99 %1; echo rc=$?", "rc=2\n", "bssh: 1: wait: No such job: %99\n"},
		// The last good job's status wins, in operand order, as in dash.
		{"(exit 3) & (exit 4) & wait %1 %2; echo rc=$?", "rc=4\n", ""},
		{"(exit 3) & (exit 4) & wait %2 %1; echo rc=$?", "rc=3\n", ""},
		// A waited job is still there for the next wait.
		{"(exit 3) & wait %1; wait %1; echo rc=$?", "rc=3\n", ""},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestWaitIllegalNumber: dash reads a wait pid operand as a number (blanks,
// one '+', decimal digits, int32 range) and says "Illegal number", status 2,
// stopping the operand list, for anything else. bssh treated the word as a
// pid that is not a child: silent, 127, and the rest of the list still waited
// for. A word that IS a number ("+5", "5 ") stays silent 127 in both.
func TestWaitIllegalNumber(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
	}{
		{"wait abc; echo rc=$?", "rc=2\n", "bssh: 1: wait: Illegal number: abc\n"},
		{"wait 5x; echo rc=$?", "rc=2\n", "bssh: 1: wait: Illegal number: 5x\n"},
		{`wait ""; echo rc=$?`, "rc=2\n", "bssh: 1: wait: Illegal number: \n"},
		{"wait 0x10; echo rc=$?", "rc=2\n", "bssh: 1: wait: Illegal number: 0x10\n"},
		{"wait 2147483648; echo rc=$?", "rc=2\n", "bssh: 1: wait: Illegal number: 2147483648\n"},
		{"wait '+ 5'; echo rc=$?", "rc=2\n", "bssh: 1: wait: Illegal number: + 5\n"},
		// dash stops at the bad word, whichever side the good pid is on.
		{"wait abc 999999; echo rc=$?", "rc=2\n", "bssh: 1: wait: Illegal number: abc\n"},
		{"wait 999999 abc; echo rc=$?", "rc=2\n", "bssh: 1: wait: Illegal number: abc\n"},
		{"(exit 3) & wait abc %1; echo rc=$?", "rc=2\n", "bssh: 1: wait: Illegal number: abc\n"},
		// A number, even oddly written, is a pid that is not a child.
		{"wait +5; echo rc=$?", "rc=127\n", ""},
		{"wait '5 '; echo rc=$?", "rc=127\n", ""},
		{"wait 2147483647; echo rc=$?", "rc=127\n", ""},
		// $! of a job bssh names itself (a subshell has no real pid at
		// start) is a job id such as g1, and waiting on it is not an
		// "Illegal number": the number rule is for words that name no job.
		{"(exit 3) & wait $!; echo rc=$?", "rc=3\n", ""},
		{"(exit 3) & p=$!; wait $p; wait $p; echo rc=$?", "rc=3\n", ""},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestWaitDoubleDash: `--` ends wait's options, as dash 0.5.12 does. A bare
// `wait --` waits for every job and returns 0, and the word after it is an
// operand, not an option. bssh passed the whole original list to the operand
// loop, so `--` itself became a pid word and both lines said
// "wait: Illegal number: --", status 2.
func TestWaitDoubleDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out, errOut string }{
		{"wait --; echo rc=$?", "rc=0\n", ""},
		{"wait -- 999999; echo rc=$?", "rc=127\n", ""},
		// A job operand after `--` is waited for like any other.
		{"(exit 3) & wait -- %1; echo rc=$?", "rc=3\n", ""},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestJobNumberReuse: after a wait collects a job, sh forgets it and the
// next background job gets %1 again, so the second `wait %1` returns the
// second job's status. bssh kept the finished job listed and numbered the
// new one %2, so `wait %1` returned the old status.
func TestJobNumberReuse(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out string }{
		{"(sleep 0.05; exit 3) & wait %1; (sleep 0.05; exit 4) & wait %1; echo rc=$?", "rc=4\n"},
		{"(sleep 0.05; exit 3) & wait %1; (sleep 0.05; exit 5) & wait %1; echo rc=$?", "rc=5\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
		})
	}
}

// TestJobNumberLowestFree: dash numbers a new background job with the lowest
// free number, not one past the highest in use. After `wait %1` collects job
// 1 while job 2 still runs, the next job is %1 again; bssh took max+1 and
// made it %3, so `jobs` listed [3] where dash lists [1].
func TestJobNumberLowestFree(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	command := "(exit 3) & sleep 0.4 & wait %1; sleep 0.4 & jobs"
	// The last sleep outlives the shell, so its writer must be safe to read
	// while it still runs.
	var out syncBuffer
	var errOut syncBuffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Command: command,
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v, want nil", err)
	}
	want := "[1] + Running                    \n[2] - Running                    \n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
}

// TestSignalFromSubshellReachesShell: a signal sent to the shell's own $$ from
// a subshell or background job reaches the shell, which is one process: its
// trap runs at the statement boundary, and an untrapped TERM ends it with
// 143. Before the fix the subshell's runner had no trap of its own and the
// signal was lost, so the shell printed only "r" and "a" and exited 0.
func TestSignalFromSubshellReachesShell(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command string
		want          string
		code          int
	}{
		{
			name:    "trapped",
			command: `trap "echo t" TERM; echo r; ( sleep 0.3; kill -TERM $$ ) & wait; echo a`,
			want:    "r\nt\na\n",
		},
		{
			name:    "untrapped",
			command: `echo r; ( sleep 0.3; kill -TERM $$ ) & wait; echo a`,
			want:    "r\n",
			code:    143,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			if tc.code != 0 {
				var status ExitStatus
				if !errors.As(err, &status) || status.ExitCode() != tc.code {
					t.Fatalf("shell = %v, want exit status %d", err, tc.code)
				}
			} else if err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.want {
				t.Errorf("stdout = %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestOutsideSignalReachesShell: a TERM, HUP or QUIT delivered to bssh from
// outside is the shell's own signal, as it is in sh: a trap runs at the
// statement boundary and the script carries on, and an untrapped one ends the
// shell with 128+n. Before the fix cmd/bssh cancelled the run first, so a
// trapped signal printed nothing and exited 143. The signal arrives on the
// channel Run registers, as os/signal delivers it.
func TestOutsideSignalReachesShell(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command string
		sig           syscall.Signal
		want          string
		code          int
	}{
		{
			name:    "trapped TERM runs the trap and carries on",
			command: `trap "echo t" TERM; sleep 0.2; echo after`,
			sig:     syscall.SIGTERM,
			want:    "t\nafter\n",
		},
		{
			name:    "trapped TERM keeps the script's exit status",
			command: `trap "echo t" TERM; sleep 0.2; echo after; exit 7`,
			sig:     syscall.SIGTERM,
			want:    "t\nafter\n",
			code:    7,
		},
		{
			name:    "untrapped TERM ends the shell with 143",
			command: `sleep 0.2; echo after`,
			sig:     syscall.SIGTERM,
			code:    143,
		},
		{
			name:    "untrapped HUP ends the shell with 129",
			command: `sleep 0.2; echo after`,
			sig:     syscall.SIGHUP,
			code:    129,
		},
		{
			// WINCH is ignored by default in sh (it is a resize, not an
			// end), so an untrapped one must not end the script.
			name:    "untrapped WINCH is ignored",
			command: `sleep 0.2; echo after`,
			sig:     syscall.SIGWINCH,
			want:    "after\n",
		},
		{
			name:    "trapped WINCH runs the trap",
			command: `trap "echo w" WINCH; sleep 0.2; echo after`,
			sig:     syscall.SIGWINCH,
			want:    "w\nafter\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			signals := make(chan os.Signal, 1)
			var out bytes.Buffer
			s := &session{net: n, signals: signals, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			go func() {
				time.Sleep(50 * time.Millisecond)
				signals <- tc.sig
			}()
			err := s.shell(context.Background())
			if tc.code != 0 {
				var status ExitStatus
				if !errors.As(err, &status) || status.ExitCode() != tc.code {
					t.Fatalf("shell = %v, want exit status %d", err, tc.code)
				}
			} else if err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.want {
				t.Errorf("stdout = %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestUntrappedTermEndsRunningCommand: an untrapped TERM delivered from
// outside ends the command running, not only the shell after it: `sleep 5`
// must stop at once with 143, as in sh, where a trapped one instead runs its
// trap after the command and carries on.
func TestUntrappedTermEndsRunningCommand(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	signals := make(chan os.Signal, 1)
	var out bytes.Buffer
	s := &session{net: n, signals: signals, opts: Options{
		In: strings.NewReader(""), Command: `sleep 5; echo after`,
		Out: &out, Err: io.Discard, Log: io.Discard,
	}}
	go func() {
		time.Sleep(50 * time.Millisecond)
		signals <- syscall.SIGTERM
	}()
	start := time.Now()
	err := s.shell(context.Background())
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("shell took %v, want the sleep ended at once", took)
	}
	var status ExitStatus
	if !errors.As(err, &status) || status.ExitCode() != 143 {
		t.Fatalf("shell = %v, want exit status 143", err)
	}
	if out.String() != "" {
		t.Errorf("stdout = %q, want nothing after the signal", out.String())
	}
}

// TestOutsideInterruptKeepsShell: Ctrl-C belongs to the command running, not
// to the shell (design: Terminals; row 3.5). An untrapped SIGINT delivered to
// bssh from outside must not end the session: an interactive shell keeps
// reading commands, as sh does. Before the fix the pending INT ended the shell
// at the next boundary with 130. A trap the script set for INT still runs.
func TestOutsideInterruptKeepsShell(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command string
		want          string
	}{
		{
			name:    "untrapped INT does not end the shell",
			command: `sleep 0.2; echo after`,
			want:    "after\n",
		},
		{
			name:    "a trapped INT runs its trap",
			command: `trap "echo t" INT; sleep 0.2; echo after`,
			want:    "t\nafter\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			signals := make(chan os.Signal, 1)
			var out bytes.Buffer
			s := &session{net: n, signals: signals, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			go func() {
				time.Sleep(50 * time.Millisecond)
				signals <- syscall.SIGINT
			}()
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.want {
				t.Errorf("stdout = %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestTrapZeroIsExit: `trap ... 0` is `trap ... EXIT`, since 0 is the null
// signal and sh reads it as EXIT here. bssh used to reject it with
// "invalid signal specification", which broke the usual cleanup trap.
func TestTrapZeroIsExit(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out string }{
		{`trap 'echo bye' 0; echo body`, "body\nbye\n"},
		{`trap 'echo bye' 0; trap`, "trap -- 'echo bye' EXIT\nbye\n"},
		{`trap 'echo bye' 0; trap - 0; echo body`, "body\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
		})
	}
}

// TestTwoTrappedSignalsBothRun: two different trapped signals pending at one
// boundary both run their traps, in ascending signal order, as sh does. bssh
// used to keep a single pending signal, so the second was dropped and only
// "first" printed where dash prints "second" then "first".
func TestTwoTrappedSignalsBothRun(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out string }{
		{
			// USR1 is 10 or 12, always below TERM (15).
			`trap "echo first" TERM; trap "echo second" USR1; ( sleep 0.05; kill -TERM $$; kill -USR1 $$ ) & wait`,
			"second\nfirst\n",
		},
		{
			`trap "echo T" TERM; trap "echo U" USR1; sleep 0.05; kill -TERM $$; kill -USR1 $$`,
			"T\nU\n",
		},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
		})
	}
}

// TestChldTrapRunsOnce: a CHLD trap runs once for a finished background job,
// not again at the next boundary. bssh printed "c c after" where sh prints
// "c after", because the process-pending CHLD was recorded beside the run
// pollChld had already done for the same job.
func TestChldTrapRunsOnce(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	var out syncBuffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Command: "trap 'echo c' CHLD; sleep 0.1 & wait $!; echo after",
		Out: &out, Err: io.Discard, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v, want nil", err)
	}
	if want := "c\nafter\n"; out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
}

// TestChldTrapForeground: sh runs the CHLD trap before the next statement
// after a foreground command too, once per finished child, with $? set to
// the child's status. bssh ran it only for background jobs.
func TestChldTrapForeground(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out string }{
		{"trap 'echo c' CHLD; sleep 0.05; echo a", "c\na\n"},
		{"trap 'echo c-$?' CHLD; sh -c 'exit 3'; echo a", "c-3\na\n"},
		// One run per finished child, not one per boundary.
		{"trap 'echo c' CHLD; sleep 0.05; sleep 0.05; echo a", "c\nc\na\n"},
		// Set after the command: no run for a child which already ended.
		{"sleep 0.05; trap 'echo c' CHLD; echo a", "a\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
		})
	}
}

// TestChldTrapAcrossLines: a script runs line by line, each line in its own
// Run. The CHLD trap for a child which finished on the previous line must
// still see that child's status in $?: Run zeroed the exit before polling,
// so bssh printed c-0 where sh prints c-3.
func TestChldTrapAcrossLines(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	dir := t.TempDir()
	path := filepath.Join(dir, "chld.sh")
	script := "trap 'echo c-$?' CHLD\nsh -c 'exit 3'\necho a\n"
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Script: path,
		Out: &out, Err: io.Discard, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v, want nil", err)
	}
	if want := "c-3\na\n"; out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
}

// TestSetTrapErrorsMatchDash: set and trap report bad options and signals
// as dash does. set: "Illegal option -Z", and "Illegal option -o name" for a
// bad -o name, both status 2 and fatal in a script. trap: "Illegal option -X"
// for any flag (dash has no -l or -p), status 2 and fatal; a bad signal is
// "trap: NAME: bad trap" with no shell prefix, status 1 and not fatal, so
// the script carries on and the valid signals before it stay trapped. bssh
// used to say `set: invalid option: "-Z"`, `trap: ...: invalid signal
// specification` (fatal), and rejected -l with a usage line.
func TestSetTrapErrorsMatchDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
	}{
		{"set -Z; echo after", "", "bssh: 1: set: Illegal option -Z\n"},
		{"set +Z; echo after", "", "bssh: 1: set: Illegal option -Z\n"},
		{"set -o badname; echo after", "", "bssh: 1: set: Illegal option -o badname\n"},
		{"set +o badname; echo after", "", "bssh: 1: set: Illegal option -o badname\n"},
		{"trap -Z; echo after", "", "bssh: 1: trap: Illegal option -Z\n"},
		{"trap -l; echo after", "", "bssh: 1: trap: Illegal option -l\n"},
		{"trap BADUXYZ; echo after", "after\n", "trap: BADUXYZ: bad trap\n"},
		{"trap NOSUCHSIG; echo after", "after\n", "trap: NOSUCHSIG: bad trap\n"},
		{"trap BAD; echo after", "after\n", "trap: BAD: bad trap\n"},
		{"trap x sigint; echo $?", "1\n", "trap: sigint: bad trap\n"},
		{
			"trap 'echo hi' INT BADU; echo $?; trap",
			"1\ntrap -- 'echo hi' INT\n",
			"trap: BADU: bad trap\n",
		},
		// A number dash knows no handler for is the same "bad trap":
		// dash keeps signals 1..64 (the real-time ones are unknown to it).
		{"trap 99; echo $?", "1\n", "trap: 99: bad trap\n"},
		{"trap 96; echo $?", "1\n", "trap: 96: bad trap\n"},
		{"trap 95; echo $?", "1\n", "trap: 95: bad trap\n"},
		{"trap 65; echo $?", "1\n", "trap: 65: bad trap\n"},
		// The owner typed `trap 100 X`: a signal number past dash's and a
		// command. dash names the command, not the number, in the error.
		{"trap 100 X; echo st=$?; echo after", "st=1\nafter\n", "trap: X: bad trap\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			fatal := strings.HasPrefix(tc.command, "set ") || strings.Contains(tc.command, "trap -")
			var status ExitStatus
			switch {
			case fatal:
				if !errors.As(err, &status) || status.ExitCode() != 2 {
					t.Fatalf("shell = %v, want exit status 2", err)
				}
			case err != nil:
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestSetVerboseEchoesLines: `set -v` echoes each line sh reads, to stderr,
// from the line after the one that turned it on until the line that turns it
// off: comments, blank lines and a statement's continuation lines included.
// It used to be accepted and do nothing.
func TestSetVerboseEchoesLines(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out, errOut string }{
		{"set -v\necho one\nset +v\necho two", "one\ntwo\n", "echo one\nset +v\n"},
		{"set -v\n# c\n\necho a \\\n  b\nset +v", "a b\n", "# c\n\necho a \\\n  b\nset +v\n"},
		{"set -v\nfor x in a b; do\n echo $x\ndone\nset +v", "a\nb\n", "for x in a b; do\n echo $x\ndone\nset +v\n"},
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

// TestSetOptionsDashAccepts: every set option dash accepts is accepted
// (it used to be "Illegal option" for -b, -m, -p, -v and the -o names
// monitor, vi, emacs, notify, privileged, nolog, stdin, ignoreeof,
// interactive, debug), and the ones dash rejects still are. -m without a
// terminal warns and leaves job control off, as dash does.
func TestSetOptionsDashAccepts(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out, errOut string }{
		{"set -b; echo ok", "ok\n", ""},
		{"set -p; echo ok", "ok\n", ""},
		{"set -v; echo ok", "ok\n", ""},
		{"set +v; echo ok", "ok\n", ""},
		{"set -o monitor; echo st=$?; set -o | grep monitor", "st=0\nmonitor         off\n", "bssh: 1: set: can't access tty; job control turned off\n"},
		{"set -m; echo st=$?", "st=0\n", "bssh: 1: set: can't access tty; job control turned off\n"},
		{"set -o emacs; set -o vi; set -o notify; set -o privileged; set -o nolog; set -o stdin; set -o debug; echo ok", "ok\n", ""},
		// dash has no pipefail: `set -o pipefail` is an illegal option,
		// status 2 (bssh used to accept it and change a pipeline's status).
		{"set -o pipefail; echo after", "", "bssh: 1: set: Illegal option -o pipefail\n"},
		// The editor option shares nothing with alias expansion: bssh
		// used to read vi's slot for it, so `set +o vi` stopped aliases.
		{"alias hi='echo HI'\nhi\nset +o vi\nhi\nset -o emacs\nhi", "HI\nHI\nHI\n", ""},
		{"set -h; echo after", "", "bssh: 1: set: Illegal option -h\n"},
		{"set -t; echo after", "", "bssh: 1: set: Illegal option -t\n"},
		{"set -Z; echo after", "", "bssh: 1: set: Illegal option -Z\n"},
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

// TestDeclOptionErrorsMatchDash: export and readonly take only -p, and
// local takes no options: a bad one is dash's wording, status 2, and fatal
// in a script. dash's export/readonly say "Illegal option -Z"; its local
// says "-Z: bad variable name" because it has no options at all.
// bssh used to accept bash's -x, -r, -a, -g and -n silently, and said
// `declare: invalid option "-Z"` (not fatal) for a bad one; -f, bash's
// function export, was kept longer and is dash's error too.
func TestDeclOptionErrorsMatchDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, errOut string }{
		{"export -Z x; echo after", "bssh: 1: export: Illegal option -Z\n"},
		{"export -x x=1; echo after", "bssh: 1: export: Illegal option -x\n"},
		{"export -n x; echo after", "bssh: 1: export: Illegal option -n\n"},
		{"f() { echo fn; }; export -f f; echo after", "bssh: 1: export: Illegal option -f\n"},
		{"export -f; echo after", "bssh: 1: export: Illegal option -f\n"},
		{"readonly -Z x; echo after", "bssh: 1: readonly: Illegal option -Z\n"},
		{"readonly -a x=1; echo after", "bssh: 1: readonly: Illegal option -a\n"},
		{"f() { local -Z x; }; f; echo after", "bssh: 1: local: -Z: bad variable name\n"},
		{"f() { local -a x; }; f; echo after", "bssh: 1: local: -a: bad variable name\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if out.String() != "" {
				t.Errorf("stdout = %q, want nothing after the error", out.String())
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestExitReturnNumber: exit and return take a decimal status, as sh (dash)
// does: an optional '+' and digits, and a negative only when it is all zeros
// ("-0", "-00" are 0); any other sign is "Illegal number" and fatal (2), and
// so is a value past the int32 range. It used to take any strconv.Atoi form,
// so `exit -1` was 255 where dash stops with 2, and it refused `exit +1`
// where dash exits 1. 300 still wraps to 44, and surrounding blanks are
// allowed. With several operands only the first is read, as sh does; bssh
// used to refuse them (bash's "too many arguments").
func TestExitReturnNumber(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command string
		want    string
		code    int
	}{
		{"exit -1; echo after", "exit: Illegal number: -1\n", 2},
		{"exit +1; echo after", "", 1},
		{"exit +300", "", 44},
		{"exit -01; echo after", "exit: Illegal number: -01\n", 2},
		{"exit -0x0; echo after", "exit: Illegal number: -0x0\n", 2},
		{"exit '+ 3'; echo after", "exit: Illegal number: + 3\n", 2},
		{"f() { return +3; }; f", "", 3},
		{"exit 1x; echo after", "exit: Illegal number: 1x\n", 2},
		{"exit 1 2; echo after", "", 1},
		{"exit 300 2", "", 44},
		{"exit abc 2; echo after", "exit: Illegal number: abc\n", 2},
		{"exit 2147483648; echo after", "exit: Illegal number: 2147483648\n", 2},
		{"exit 300", "", 44},
		{"exit ' 7 '", "", 7},
		{"f() { return -1; }; f; echo after", "return: Illegal number: -1\n", 2},
		{"f() { return 1x; }; f; echo after", "return: Illegal number: 1x\n", 2},
		{"f() { return 2147483648; }; f; echo after", "return: Illegal number: 2147483648\n", 2},
		{"f() { return 300; }; f", "", 44},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		var status ExitStatus
		err := s.shell(context.Background())
		if !errors.As(err, &status) {
			t.Fatalf("%q: shell = %v, want exit status %d", tc.command, err, tc.code)
		}
		if status.ExitCode() != tc.code {
			t.Errorf("%q: exit status = %d, want %d", tc.command, status.ExitCode(), tc.code)
		}
		if got := out.String(); got != "" {
			t.Errorf("%q: stdout = %q, want nothing after the error", tc.command, got)
		}
		if !strings.Contains(errOut.String(), tc.want) {
			t.Errorf("%q: stderr = %q, want %q", tc.command, errOut.String(), tc.want)
		}
	}
}

// TestInvalidVarNameMatchesDash: a name that is not an identifier is dash's
// "<builtin>: <name>: bad variable name", and the status is 2. It is fatal
// for the declarations and for unset (a special builtin's error, and local's
// too), but read and getopts carry on. dash reports this at run time, so
// `export 1x=2` still runs what comes before it. bssh used to say Bash's
// "`1x': not a valid identifier" with status 1 and carry on, and its parser
// refused `export 1x=2` before anything ran.
func TestInvalidVarNameMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, errOut, out string
		code                 int
	}{
		{"export 1x; echo after", "bssh: 1: export: 1x: bad variable name\n", "", 2},
		{"export 1x=2; echo after", "bssh: 1: export: 1x: bad variable name\n", "", 2},
		{"export x=1 1y=2; echo after", "bssh: 1: export: 1y: bad variable name\n", "", 2},
		{"readonly 1x=2; echo after", "bssh: 1: readonly: 1x: bad variable name\n", "", 2},
		{"f() { local 1x; }; f; echo after", "bssh: 1: local: 1x: bad variable name\n", "", 2},
		{"f() { local 1x=2; }; f; echo after", "bssh: 1: 1x: bad variable name\n", "", 2},
		{"unset 1x; echo after", "bssh: 1: unset: 1x: bad variable name\n", "", 2},
		{"unset ''; echo after", "bssh: 1: unset: : bad variable name\n", "", 2},
		// read and getopts only fail this command: the script carries on.
		{"read 1x; echo st=$?", "bssh: 1: read: 1x: bad variable name\n", "st=2\n", 0},
		{"getopts a 1x; echo st=$?", "bssh: 1: getopts: 1x: bad variable name\n", "st=2\n", 0},
		// dash runs the commands before the bad declaration.
		{"echo before; export 1x=2", "bssh: 1: export: 1x: bad variable name\n", "before\n", 2},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			var status ExitStatus
			switch {
			case tc.code == 0:
				if err != nil {
					t.Fatalf("shell = %v, want nil", err)
				}
			case !errors.As(err, &status) || status.ExitCode() != tc.code:
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
			if got := errOut.String(); got != tc.errOut {
				t.Errorf("stderr = %q, want %q", got, tc.errOut)
			}
		})
	}
}

// TestExitTrapStatus: an `exit` inside a trap keeps its own status, as in
// dash and bash: `trap 'exit 4' EXIT; exit 0` ends with 4, `exit 0` in the
// trap over `exit 5` ends with 0, and a trap that runs no exit leaves the
// status alone. bssh used to restore the pre-trap status, so the trap's exit
// was lost. `trap 'trap "exit 9" EXIT' EXIT` does not run the inner trap
// again, so the status stays 0.
func TestExitTrapStatus(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command string
		code    int
		out     string
	}{
		{`trap "exit 4" EXIT; exit 0`, 4, ""},
		{`trap "exit" EXIT; exit 6`, 6, ""},
		{`trap "echo x; exit 3" EXIT; exit 0`, 3, "x\n"},
		{`trap "false" EXIT; exit 5`, 5, ""},
		{`trap "exit 0" EXIT; exit 5`, 0, ""},
		{`trap "trap \"exit 9\" EXIT" EXIT; exit 0`, 0, ""},
		{`trap "exit 4" EXIT; (exit 2); exit 0`, 4, ""},
		{`trap "exit 4" EXIT; false`, 4, ""},
		{`trap "exit 4" TERM; kill -TERM $$; echo after`, 4, ""},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			var status ExitStatus
			switch {
			case tc.code == 0:
				if err != nil {
					t.Fatalf("shell = %v, want nil", err)
				}
			case !errors.As(err, &status) || status.ExitCode() != tc.code:
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// TestSubshellExitTrap: a subshell runs its own EXIT trap at its own exit,
// as dash and bash do, and takes its status: `( trap 'echo bye' EXIT )`
// prints bye, `( trap 'exit 4' EXIT ); echo st=$?` gives st=4, and a trap
// which runs no exit leaves the subshell's status alone. The parent's trap
// does not run in the subshell, only the one set inside it. The trap's output
// in `$( )` goes to the terminal, not the captured value, and its exit sets
// the substitution's status. bssh used to run no EXIT trap in a subshell.
func TestSubshellExitTrap(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command string
		code    int
		out     string
	}{
		{`( trap "echo bye" EXIT ); echo after`, 0, "bye\nafter\n"},
		{`( trap "exit 4" EXIT ); echo st=$?`, 0, "st=4\n"},
		{`( trap "false" EXIT; exit 5 ); echo st=$?`, 0, "st=5\n"},
		{`( trap "exit 3" EXIT; exit 5 ); echo st=$?`, 0, "st=3\n"},
		{`( trap "echo bye" EXIT; exit 5 ); echo st=$?`, 0, "bye\nst=5\n"},
		{`trap "echo parent" EXIT; ( trap "echo sub" EXIT ); echo after`, 0, "sub\nafter\nparent\n"},
		{`trap "echo parent" EXIT; ( : ); echo after`, 0, "after\nparent\n"},
		{`x=$( trap "echo sub" EXIT ); echo "[$x]"`, 0, "[sub]\n"},
		{`x=$( trap "echo bye; exit 3" EXIT; echo in ); echo "x=$x st=$?"`, 0, "x=in\nbye st=3\n"},
		{`trap "echo p" EXIT; x=$( : ); echo "[$x]"`, 0, "[]\np\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			var status ExitStatus
			switch {
			case tc.code == 0:
				if err != nil {
					t.Fatalf("shell = %v, want nil", err)
				}
			case !errors.As(err, &status) || status.ExitCode() != tc.code:
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// TestHash: `hash NAME` checks that NAME is a function, builtin or file on
// PATH, as dash does; it printed nothing and exited 0 for a name that does
// not exist. dash's hash has no table to print and no -t/-p, so only -r is
// accepted, and an option error is status 2.
func TestHash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		{"hash nosuchcmd", "", "bssh: 1: hash: nosuchcmd: not found\n", 1},
		{"hash nosuchcmd; echo rc=$?", "rc=1\n", "bssh: 1: hash: nosuchcmd: not found\n", 0},
		{"hash echo cd f", "", "", 0},
		{"hash echo nosuchcmd cd; echo rc=$?", "rc=1\n", "bssh: 1: hash: nosuchcmd: not found\n", 0},
		{"hash -r; echo rc=$?", "rc=0\n", "", 0},
		{"hash", "", "", 0},
		// The table lists sorted by name, and -r clears it.
		{"hash ls; hash cat; hash", "/usr/bin/cat\n/usr/bin/ls\n", "", 0},
		{"hash ls; hash -r; hash; echo rc=$?", "rc=0\n", "", 0},
		// A name in the table is a tracked alias.
		{"ls >/dev/null; type ls", "ls is a tracked alias for /usr/bin/ls\n", "", 0},
		{"hash ls; command -V ls", "ls is a tracked alias for /usr/bin/ls\n", "", 0},
		{"command -V ls", "ls is /usr/bin/ls\n", "", 0},
		{"hash -t", "", "bssh: 1: hash: Illegal option -t\n", 2},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: "f() { :; }; " + tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			var status ExitStatus
			switch {
			case tc.code == 0:
				if err != nil {
					t.Fatalf("shell = %v, want nil", err)
				}
			case !errors.As(err, &status) || status.ExitCode() != tc.code:
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestArithmErrorInSubshellQuotesExpr: an arithmetic error inside a
// subshell quotes the expression as written, as dash does at top level and
// in a subshell: `arithmetic expression: division by zero: "1/0"`. The
// subshell used to lose the program's text, so it printed the message
// without the quoted expression.
func TestArithmErrorInSubshellQuotesExpr(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	var out, errOut bytes.Buffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Command: "( echo $((1/0)) ); echo after $?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	_ = s.shell(context.Background())
	want := "bssh: 1: arithmetic expression: division by zero: \"1/0\"\n"
	if got := errOut.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
	if got := out.String(); got != "after 2\n" {
		t.Errorf("stdout = %q, want %q", got, "after 2\n")
	}
}

// TestBrokenPipeKeepsShell: a builtin writing into a pipe whose reader is
// gone gets EPIPE, and the kernel then delivers SIGPIPE to the shell. sh
// ignores SIGPIPE in the shell itself (only children die of it), so the
// script carries on; bssh had registered SIGPIPE as a process signal, so the
// pending one ended the shell at the next statement boundary with 141. The
// signals channel is registered as Run does, or Go leaves SIGPIPE ignored
// and the bug cannot show.
func TestBrokenPipeKeepsShell(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, interp.ProcessSignals...)
	defer signal.Stop(signals)
	var out syncBuffer
	s := &session{net: n, signals: signals, opts: Options{
		In: strings.NewReader(""), Command: `i=0; while [ $i -lt 3 ]; do i=$((i+1)); echo hi | false; echo iter $i; done; echo end`,
		Out: &out, Err: io.Discard, Log: io.Discard,
	}}
	// The gate hung here for 10 minutes once (2026-12-17): the shell never
	// returned, and the package timeout dumped it inside echo's write to the
	// broken pipe, with every other goroutine idle. It has not reproduced
	// (hundreds of runs), so the wait is bounded: a recurrence fails this
	// test by name in seconds instead of hiding as a package timeout.
	done := make(chan error, 1)
	go func() { done <- s.shell(context.Background()) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("shell = %v, want nil", err)
		}
	case <-time.After(20 * time.Second):
		// The stuck shell is still running: dump every goroutine so the
		// failure names where, not just that.
		buf := make([]byte, 1<<20)
		n := runtime.Stack(buf, true)
		t.Fatalf("the shell did not return in 20s (stdout so far %q): a builtin's write into the broken pipe is stuck\n%s", out.String(), buf[:n])
	}
	if want := "iter 1\niter 2\niter 3\nend\n"; out.String() != want {
		t.Errorf("stdout = %q, want %q", out.String(), want)
	}
}

// TestKillPipeSelf: an explicit `kill -PIPE $$` is fatal (141) untrapped,
// runs its trap trapped, and is ignored under trap ”, as in dash; but a
// kernel-delivered SIGPIPE from a broken pipe fires no PIPE trap, also as
// in dash. aa1d240 conflated the two: PIPE joined ignoredByDefault and a
// `sig == 13` arm in killOwn ahead of the fatal default, so the explicit
// kill was swallowed (`kill -PIPE $$; echo after` printed after, exit 0).
// The delivered case is asserted with the channel registered as Run does,
// or Go leaves SIGPIPE ignored and the case cannot show.
func TestKillPipeSelf(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command string
		want          string
		code          int
		delivered     bool
	}{
		{
			name:    "explicit kill untrapped ends with 141",
			command: `kill -PIPE $$; echo after`,
			code:    141,
		},
		{
			name:    "explicit kill trapped runs the trap",
			command: `trap 'echo T' PIPE; kill -PIPE $$; echo after`,
			want:    "T\nafter\n",
		},
		{
			name:    "explicit kill ignored carries on",
			command: `trap '' PIPE; kill -PIPE $$; echo after`,
			want:    "after\n",
		},
		{
			name:      "kernel broken pipe fires no trap",
			command:   `trap 'echo T' PIPE; { sleep 0.3; echo hi; } | true; echo after`,
			want:      "after\n",
			delivered: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			if tc.delivered {
				signals := make(chan os.Signal, 8)
				signal.Notify(signals, interp.ProcessSignals...)
				defer signal.Stop(signals)
				s.signals = signals
			}
			err := s.shell(context.Background())
			if tc.code != 0 {
				var status ExitStatus
				if !errors.As(err, &status) || status.ExitCode() != tc.code {
					t.Fatalf("shell = %v, want exit status %d", err, tc.code)
				}
			} else if err != nil {
				t.Fatalf("shell = %v, want nil", err)
			}
			if out.String() != tc.want {
				t.Errorf("stdout = %q, want %q", out.String(), tc.want)
			}
		})
	}
}

// TestTrapKillUncatchable: SIGKILL cannot be caught or ignored. sh accepts
// `trap CMD KILL` (and lists it) but `kill -9 $$` still ends the shell with
// 137; bssh ran the trap and carried on with 0.
func TestTrapKillUncatchable(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, command string }{
		{"trap cmd", `trap 'echo k' KILL; kill -9 $$; echo after`},
		{"trap ignored", `trap '' KILL; kill -9 $$; echo after`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: io.Discard, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 137 {
				t.Fatalf("shell = %v, want exit status 137", err)
			}
			if out.String() != "" {
				t.Errorf("stdout = %q, want empty", out.String())
			}
		})
	}
}

// TestStdinArithmErrorQuotesExpression: a program on stdin is the program's
// text, so an arithmetic error quotes the expression as written, as it does
// for a script file or a COMMAND line: dash says `arithmetic expression:
// division by zero: "1/0"`. bssh used to leave stdin's text unknown and drop
// the quoted expression. Status and fatality already matched dash: 2, and the
// rest of the program does not run.
func TestStdinArithmErrorQuotesExpression(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	var out, errOut bytes.Buffer
	s := &session{net: n, opts: Options{
		In:  strings.NewReader("echo $((1/0))\necho after\n"),
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	var status ExitStatus
	err := s.shell(context.Background())
	if !errors.As(err, &status) || status.ExitCode() != 2 {
		t.Fatalf("shell = %v, want exit status 2", err)
	}
	if want := "bssh: 1: arithmetic expression: division by zero: \"1/0\"\n"; errOut.String() != want {
		t.Errorf("stderr = %q, want %q", errOut.String(), want)
	}
	if out.Len() != 0 {
		t.Errorf("stdout = %q, want nothing: the error is fatal and 'after' does not run", out.String())
	}
}

// TestArithmSubscriptRejected: dash's arithmetic lexer has no `[` token, so a
// subscript after a name in $(( )) is a parse error, not a value: `x[1/0]`
// never divides, and `x[i++]` has no side effect. bssh used to evaluate the
// subscript, as bash does. Measured with dash 0.5.12.
func TestArithmSubscriptRejected(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command string
		code          int
		out, errOut   string
	}{
		{"no side effect", `unset x; i=0; echo $((x[i++])); echo "i=$i"`, 2, "", "bssh: 1: arithmetic expression: expecting EOF: \"x[i++]\"\n"},
		{"no division", "echo $((x[1/0]))\necho after", 2, "", "bssh: 1: arithmetic expression: expecting EOF: \"x[1/0]\"\n"},
		{"inside parentheses", `echo $(( (a[1]) ))`, 2, "", "bssh: 1: arithmetic expression: expecting ')': \" (a[1]) \"\n"},
		{"assignment", `echo $(( a[1] = 5 ))`, 2, "", "bssh: 1: arithmetic expression: expecting EOF: \" a[1] = 5 \"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(tc.command), Out: &out, Err: &errOut, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			var status ExitStatus
			switch {
			case tc.code == 0:
				if err != nil {
					t.Fatalf("shell = %v, want nil", err)
				}
			case !errors.As(err, &status) || status.ExitCode() != tc.code:
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestArithmIncrementMatchesDash: dash's arithmetic lexer has no `++`/`--`
// token, so a doubled sign is two unary signs (`5--2` is 5 - -2) and a
// postfix `x++` is a primary followed by junk, an error. bssh had a `++`/`--`
// token and evaluated both as bash does.
func TestArithmIncrementMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		{"echo $(( 5--2 )) $(( 5++2 ))", "7 7\n", "", 0},
		{`a=3; y=2; echo $(( a -- y ))`, "5\n", "", 0},
		{"x=5; echo $(( ++x )) $x", "5 5\n", "", 0},
		{"x=5; echo $(( x++ + 1 )) $x", "6 5\n", "", 0},
		{`echo $(( 2**3 ))`, "", "bssh: 1: arithmetic expression: expecting primary: \" 2**3 \"\n", 2},
		{"x=5; echo $(( x++ ))", "", "bssh: 1: arithmetic expression: expecting primary: \" x++ \"\n", 2},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			var status ExitStatus
			switch {
			case tc.code == 0:
				if err != nil {
					t.Fatalf("shell = %v, want nil", err)
				}
			case !errors.As(err, &status) || status.ExitCode() != tc.code:
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestTestEqualEqualMatchesDash: dash's [ and test have no == operator, so
// `[ x == x ]` is "[: x: unexpected operator", status 2, and the script
// carries on; `=` and `!=` still compare. bssh, following bash, accepted
// == and returned 0.
func TestTestEqualEqualMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out, errOut string
		code                 int
	}{
		{"[ x == x ]; echo $?", "2\n", "bssh: 1: [: x: unexpected operator\n", 0},
		{"test x == x; echo $?", "2\n", "bssh: 1: test: x: unexpected operator\n", 0},
		{"[ x == ]; echo $?", "2\n", "bssh: 1: [: x: unexpected operator\n", 0},
		{"[ x = x ]; echo $?", "0\n", "", 0},
		{"[ x != y ]; echo $?", "0\n", "", 0},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			var status ExitStatus
			switch {
			case tc.code == 0:
				if err != nil {
					t.Fatalf("shell = %v, want nil", err)
				}
			case !errors.As(err, &status) || status.ExitCode() != tc.code:
				t.Fatalf("shell = %v, want exit status %d", err, tc.code)
			}
			if out.String() != tc.out {
				t.Errorf("stdout = %q, want %q", out.String(), tc.out)
			}
			if errOut.String() != tc.errOut {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.errOut)
			}
		})
	}
}

// TestStrayKeywordMatchesDash: a closing word or ) where no construct is
// open says dash's `Syntax error: "fi" unexpected`, with
// `(expecting "...")` naming what the innermost open construct wants,
// and exits 2. bssh said "`fi` can only be used to end an `if`". Every
// line was measured against /bin/dash; the prefix is dash's
// (`NAME: LINE: `), with bssh as the name, as dash calls itself dash.
func TestStrayKeywordMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for command, want := range map[string]string{
		"echo hi; fi":                   `Syntax error: "fi" unexpected`,
		"if true; fi":                   `Syntax error: "fi" unexpected (expecting "then")`,
		"if true; then :; done":         `Syntax error: "done" unexpected (expecting "fi")`,
		"if true; then :; else :; done": `Syntax error: "done" unexpected (expecting "fi")`,
		"while true; fi":                `Syntax error: "fi" unexpected (expecting "do")`,
		"while true; esac":              `Syntax error: "esac" unexpected (expecting "do")`,
		"while true; do :; fi":          `Syntax error: "fi" unexpected (expecting "done")`,
		"for i in a; do :; fi":          `Syntax error: "fi" unexpected (expecting "done")`,
		"case x in x) :; fi":            `Syntax error: "fi" unexpected (expecting ";;")`,
		"case x in x) :; done":          `Syntax error: "done" unexpected (expecting ";;")`,
		`{ echo hi; fi }`:               `Syntax error: "fi" unexpected (expecting "}")`,
		`( echo hi; fi`:                 `Syntax error: "fi" unexpected (expecting ")")`,
		`echo $(fi)`:                    `Syntax error: "fi" unexpected (expecting ")")`,
		`( echo hi; esac`:               `Syntax error: "esac" unexpected (expecting ")")`,
		"if true; then :; esac":         `Syntax error: "esac" unexpected (expecting "fi")`,
		// No open construct: dash names the word alone.
		"echo hi; esac": `Syntax error: "esac" unexpected`,
		"echo hi; }":    `Syntax error: "}" unexpected`,
		"echo hi; )":    `Syntax error: ")" unexpected`,
		"echo hi; then": `Syntax error: "then" unexpected`,
		"echo hi; do":   `Syntax error: "do" unexpected`,
		"echo hi; done": `Syntax error: "done" unexpected`,
		"echo hi; else": `Syntax error: "else" unexpected`,
		"echo hi; elif": `Syntax error: "elif" unexpected`,
		// The word could end the innermost construct: dash says nothing
		// more, as after a second fi.
		"if true; then :; fi fi": `Syntax error: "fi" unexpected`,
	} {
		t.Run(command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if got, want := errOut.String(), "bssh: 1: "+want+"\n"; got != want {
				t.Errorf("stderr = %q, want %q", got, want)
			}
		})
	}
}

// TestJobsListingMatchesDash: the jobs listing is dash's, not bash's: newest
// first with + on the newest and - on the next, the state padded to 33
// columns and no command text, and a finished job listed once then forgotten,
// which shifts the marks up. bssh used to print `[1]+  Running ... sleep &`
// with the command, oldest first, and kept finished jobs in the table.
func TestJobsListingMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out string
	}{
		{
			"sleep 3 & sleep 3 & jobs",
			"[2] + Running                    \n" +
				"[1] - Running                    \n",
		},
		{
			"(exit 3) & sleep 0.2; jobs; jobs",
			"[1] + Done(3)                    \n",
		},
		{
			"false & sleep 3 & sleep 0.2; jobs",
			"[2] + Running                    \n" +
				"[1] - Done(1)                    \n",
		},
		{
			"sleep 3 & sleep 3 & sleep 3 & jobs",
			"[3] + Running                    \n" +
				"[2] - Running                    \n" +
				"[1]   Running                    \n",
		},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v", err)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// TestDollarBangIsAPid: $! of a background command that starts one external
// program is its real process id, as in dash, not the job id g1; `wait $!`
// and `jobs -p` use it too. bssh's exec handler is a middleware in front of
// the default one, so the shell used to give up on the real pid whenever
// bssh ran the program. A builtin or a function in the background still has
// no pid of its own, and keeps the job id.
func TestDollarBangIsAPid(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		command, out string
	}{
		{"sleep 0.1 & case $! in *[!0-9]*) echo notnum ;; *) echo num ;; esac; wait", "num\n"},
		{"sleep 0.1 & p=$!; wait $p; echo wait=$?", "wait=0\n"},
		{"sleep 0.1 & case $(jobs -p) in *[!0-9]*) echo notnum ;; *) echo num ;; esac; wait", "num\n"},
		{"(exit 0) & case $! in *[!0-9]*) echo notnum ;; *) echo num ;; esac; wait", "notnum\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v", err)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q (stderr %q)", got, tc.out, errOut.String())
			}
		})
	}
}

// TestJobsAfterWaitMatchesDash: a job a wait has collected is still listed
// once, as Done, and dropped by the next listing or by the next background
// job; jobs -p lists it without consuming it. bssh dropped a waited job from
// the listing before printing it, so dash's one Done line was missing.
func TestJobsAfterWaitMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out string }{
		{
			"sleep 0.3 & (exit 3) & wait %2; jobs; jobs",
			"[2] + Done(3)                    \n" +
				"[1] + Running                    \n" +
				"[1] + Running                    \n",
		},
		{
			// Both explicit waits first: a sleep would run dash's SIGCHLD
			// handler, which forgets the finished job before jobs lists it.
			"(exit 3) & (exit 4) & wait %2; wait %1; jobs; jobs",
			"[2] + Done(4)                    \n" +
				"[1] + Done(3)                    \n",
		},
		{
			"sleep 0.1 & p=$!; wait $p; jobs; jobs",
			"[1] + Done                       \n",
		},
		{
			// A bare wait collects every job and lists each once as Done,
			// then drops it; before, it hid the job and listed nothing.
			"sleep 0.1 & wait; jobs; jobs",
			"[1] + Done                       \n",
		},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v", err)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// TestUnclosedConstructWordingMatchesDash: an open construct at the end of
// the input is worded by dash as what it was still waiting for, not by the
// pair it never closed: `{ a` is `end of file unexpected (expecting "}")`,
// `if true; then` names `fi`. An empty list before the closing token names
// the token instead: `{ }` is `"}" unexpected`. bssh said "reached EOF
// without matching `{` with `}`" and "`then` must be followed by a
// statement list". Measured with dash 0.5.12.
func TestUnclosedConstructWordingMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, script, want string }{
		{"block", "{ a\n", `Syntax error: end of file unexpected (expecting "}")`},
		{"function block", "f() { a\n", `Syntax error: end of file unexpected (expecting "}")`},
		{"subshell", "( a\n", `Syntax error: end of file unexpected (expecting ")")`},
		{"empty subshell at eof", "(\n", `Syntax error: end of file unexpected (expecting ")")`},
		{"empty subshell after comment", "( # c\n", `Syntax error: end of file unexpected (expecting ")")`},
		{"lone semicolon", ";\n", `Syntax error: ";" unexpected`},
		{"lone ampersand", "&\n", `Syntax error: "&" unexpected`},
		{"lone double semicolon", ";;\n", `Syntax error: ";;" unexpected`},
		{"lone and and", "&&\n", `Syntax error: "&&" unexpected`},
		{"lone or or", "||\n", `Syntax error: "||" unexpected`},
		{"lone pipe", "|\n", `Syntax error: "|" unexpected`},
		{"pipe amp at start", "|& b\n", `Syntax error: "|" unexpected`},
		{"semi and at start", ";&\n", `Syntax error: ";" unexpected`},
		{"dbl semi and at start", ";;&\n", `Syntax error: ";;" unexpected`},
		{"semicolon first in block", "{ ; }\n", `Syntax error: ";" unexpected`},
		{"semicolon first in subshell", "( ; )\n", `Syntax error: ";" unexpected`},
		{"semicolon first in then", "if true; then ; fi\n", `Syntax error: ";" unexpected`},
		{"semicolon first in while", "while ; do :; done\n", `Syntax error: ";" unexpected`},
		{"semicolon first in subshell after stmt", "a ; ( ; b )\n", `Syntax error: ";" unexpected`},
		{"double quote at eof", "echo \"a\n", `Syntax error: Unterminated quoted string`},
		{"single quote at eof", "echo 'a\n", `Syntax error: Unterminated quoted string`},
		{"backquote at eof", "echo `a\n", `Syntax error: EOF in backquote substitution`},
		{"backquote inside double quote at eof", "echo \"`a\n", `Syntax error: EOF in backquote substitution`},
		{"double quote inside parameter expansion at eof", "echo ${a:-\"x\n", `Syntax error: Unterminated quoted string`},
		{"unclosed parameter expansion", "echo ${\n", `Syntax error: Missing '}'`},
		{"unclosed parameter expansion operator", "echo ${a:-\n", `Syntax error: Missing '}'`},
		{"bare parameter at eof", "echo ${a\n", `Syntax error: Missing '}'`},
		{"exclamation parameter at eof", "echo ${!a\n", `Syntax error: Missing '}'`},
		{"length parameter at eof", "echo ${#a\n", `Syntax error: Missing '}'`},
		{"index at eof", "echo ${a[\n", `Syntax error: Missing '}'`},
		{"double quote inside backquote at eof", "echo `\"a\n", `Syntax error: EOF in backquote substitution`},
		{"single quote inside backquote at eof", "echo `'a\n", `Syntax error: EOF in backquote substitution`},
		{"command substitution", "echo $(\n", `Syntax error: end of file unexpected (expecting ")")`},
		{"if body", "if true; then\n", `Syntax error: end of file unexpected (expecting "fi")`},
		{"while body", "while true; do\n", `Syntax error: end of file unexpected (expecting "done")`},
		{"for body", "for x in a; do\n", `Syntax error: end of file unexpected (expecting "done")`},
		{"if condition", "if true\n", `Syntax error: end of file unexpected (expecting "then")`},
		{"for header", "for x in a\n", `Syntax error: end of file unexpected (expecting "do")`},
		{"case word", "case a\n", `Syntax error: end of file unexpected (expecting "in")`},
		{"case pattern", "case a in\n", `Syntax error: end of file unexpected (expecting ")")`},
		{"case item", "case a in b)\n", `Syntax error: end of file unexpected (expecting ";;")`},
		{"empty block", "{ }\n", `Syntax error: "}" unexpected`},
		{"empty subshell", "( )\n", `Syntax error: ")" unexpected`},
		{"empty if body", "if true; then fi\n", `Syntax error: "fi" unexpected`},
		{"fi where then", "if true; fi\n", `Syntax error: "fi" unexpected (expecting "then")`},
		{"done where do", "while true; done\n", `Syntax error: "done" unexpected (expecting "do")`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "construct.sh")
			if err := os.WriteFile(path, []byte(tc.script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if !strings.Contains(errOut.String(), tc.want) {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.want)
			}
		})
	}
}

// TestUnclosedParameterExpansionLineMatchesDash: dash names `Missing '}'`
// on the line its input reader had reached, not the parser's line and not
// one past the last newline: `echo ${a\n` is 1 but `echo ${a x\n` is 2 (a
// newline read inside the expansion counts), `echo ${a\n${b\n` is 1 (the
// first newline is pushed back and read again), `\n\necho ${a` is 3, and
// `echo ${a\nb\nc\n` is 3. Measured with dash 0.5.12; the model is
// dashMissingBraceLine.
func TestUnclosedParameterExpansionLineMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name     string
		script   string
		wantLine string
	}{
		{"one line", "echo ${a\n", "1"},
		{"no trailing newline", "echo ${a", "1"},
		{"blank line after", "echo ${a\n\n", "2"},
		{"two lines after", "echo ${a\nb\nc\n", "3"},
		{"blank lines before", "\n\necho ${a", "3"},
		{"blank lines before and after", "\n\necho ${a\nx\n", "4"},
		{"expansion on a later line", "echo hi\necho ${a\n", "2"},
		{"newline inside the expansion", "echo ${a x\n", "2"},
		{"operator at the newline", "echo ${a:-\n", "2"},
		{"two expansions", "echo ${a\n${b\n", "1"},
		{"second expansion closed", "echo ${a:-${b}\n", "2"},
		{"length of a positional", "echo ${#1\n", "2"},
		{"positional", "echo ${1\n", "1"},
		{"closed then new one", "echo ${a}\n${b\n", "2"},
		{"closed then new one on a line", "echo ${a}\n${b x\n", "3"},
		{"trim left closed then new one", "echo ${a#x}\n${c\n", "2"},
		{"backslash-newline", "echo ${a\\\n", "2"},
		{"plain variable before unclosed expansion", "echo ${1)\\\n#$x${\n", "2"},
		{"plain variable before an unclosed name", "echo ${1)\\\n#$x${a\n", "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "construct.sh")
			if err := os.WriteFile(path, []byte(tc.script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err == nil {
				t.Fatal("shell = nil, want a syntax error")
			}
			if want := ": " + tc.wantLine + ": Syntax error: Missing '}'"; !strings.Contains(errOut.String(), want) {
				t.Errorf("stderr = %q, want %q", errOut.String(), want)
			}
		})
	}
}

// TestCaseWordingMatchesDash: the case header and pattern errors are worded
// by dash as the token it found and what it was waiting for, not by the
// construct: `case` + newline is `newline unexpected (expecting word)`,
// `case a ;` is `";" unexpected (expecting "in")`, `case a in b` + newline
// is `newline unexpected (expecting ")")`, `case a in b c` is `word
// unexpected (expecting ")")`. bssh said "`case` must be followed by a
// word", "`case x` must be followed by `in`" and "case patterns must be
// separated with `|`". Measured with dash 0.5.12.
func TestCaseWordingMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, script, out, want string }{
		{"word newline", "case\n", "", `Syntax error: newline unexpected (expecting word)`},
		{"word semicolon", "case ;\n", "", `Syntax error: ";" unexpected (expecting word)`},
		{"word end of file", "case", "", `Syntax error: end of file unexpected (expecting word)`},
		{"word redirection", "case > a\n", "", `Syntax error: redirection unexpected (expecting word)`},
		{"in word", "case a b\n", "", `Syntax error: word unexpected (expecting "in")`},
		{"in semicolon", "case a ;\n", "", `Syntax error: ";" unexpected (expecting "in")`},
		{"in end of file", "case a", "", `Syntax error: end of file unexpected (expecting "in")`},
		{"in after newline", "case a\nin a) echo hi;; esac\n", "hi\n", ""},
		{"pattern newline", "case a in b\n", "", `Syntax error: newline unexpected (expecting ")")`},
		{"pattern semicolon", "case a in b;\n", "", `Syntax error: ";" unexpected (expecting ")")`},
		{"pattern word", "case a in b c\n", "", `Syntax error: word unexpected (expecting ")")`},
		{"pattern left paren", "case a in b(\n", "", `Syntax error: "(" unexpected (expecting ")")`},
		{"pattern dbl semicolon", "case a in b;;\n", "", `Syntax error: ";;" unexpected (expecting ")")`},
		{"pattern pipe end of file", "case a in b|", "", `Syntax error: end of file unexpected (expecting ")")`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "case.sh")
			if err := os.WriteFile(path, []byte(tc.script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			err := s.shell(context.Background())
			if tc.want == "" {
				if err != nil || out.String() != tc.out {
					t.Fatalf("shell = %v, stdout = %q, want %q", err, out.String(), tc.out)
				}
				return
			}
			var status ExitStatus
			if !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if !strings.Contains(errOut.String(), tc.want) {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.want)
			}
		})
	}
}

// TestBadSubstitutionWordingMatchesDash: dash scans ${...} to its closing `}`
// before judging the expansion, so a malformed one that does close is `Bad
// substitution`, whatever inside it failed: an empty name, an `@` operator it
// does not know, or a subscript it does not have. Measured with dash 0.5.12.
func TestBadSubstitutionWordingMatchesDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ name, script string }{
		{"empty name", "echo ${}\n"},
		{"at operator", "echo ${a@}\n"},
		{"index at brace", "echo ${a[}\n"},
		// A subscript is no dash syntax at all: whatever fails inside it,
		// dash rejects the closed expansion whole. (A subscript that parses
		// is a separate, recorded divergence: bssh evaluates it.)
		{"index unclosed bracket", "echo ${a[1}\n"},
		{"index dangling operator", "echo ${a[1+]}\n"},
		{"index colon", "echo ${a[:]}\n"},
		{"index special parameter", "echo ${@[1]}\n"},
		// Past the parser's first 1 KiB read the buffer is refilled while
		// the subscript is parsed; the discarded bytes are kept so the
		// closing `}` can still be found.
		{"index past first read", "echo ${a[" + strings.Repeat("1+", 1000) + "]}\n"},
		// The `}` is the last byte: the input ended at it, but it still
		// closes the expansion, so dash rejects it as Bad substitution.
		{"index open at brace at eof", "echo ${a[1}"},
		{"index empty at brace at eof", "echo ${a[}"},
		{"index operator at brace at eof", "echo ${a[1+}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "construct.sh")
			if err := os.WriteFile(path, []byte(tc.script), 0o600); err != nil {
				t.Fatal(err)
			}
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Script: path,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if want := "Bad substitution"; !strings.Contains(errOut.String(), want) {
				t.Errorf("stderr = %q, want %q", errOut.String(), want)
			}
		})
	}
}

// TestPrefixedCompoundCommandSaysHow: a /<member>/ prefix is part of the first
// WORD, so `/router/if ...; then ...` is a command named "/router/if" and the
// `then` is a stray keyword, as dash says for the same text (#984). The line
// that follows says the prefix runs one program and what to type instead: for
// a compound command, stand on the member first. A member left out of the
// session says it is offline, since cd there would fail too.
func TestPrefixedCompoundCommandSaysHow(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "router", Host: "me@router", Kind: netfile.SSH},
	}}
	standHint := "bssh: /router/ runs one program: for a compound command, stand on router first: cd /router && ... (or open bssh home and cd /router)"
	offlineHint := "bssh: /router/ runs one program, so a compound command after it is a syntax error: router is offline in this session, and cd /router would fail too; bssh show home lists its machines"
	// The line is printed after the parse error the shell already words as
	// dash does; the case itself is checked here.
	for _, tc := range []struct {
		name, command, want string
		offline             bool
	}{
		{"loop", "/router/for p in a b; do echo $p; done", standHint, false},
		{"if", "/router/if true; then echo hi; fi", standHint, false},
		{"offline", "/router/for p in a b; do echo $p; done", offlineHint, true},
		// One program after the prefix is the documented use: no line.
		{"one program", "/router/ls -l", "", false},
		// A network has no member by that name: no line.
		{"no member", "/nosuch/for p in a; do echo $p; done", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &session{net: net, offline: map[string]bool{}}
			if tc.offline {
				s.offline["router"] = true
			}
			if got := s.prefixedKeywordHint(tc.command+"\n", 1); got != tc.want {
				t.Errorf("prefixedKeywordHint(%q) = %q, want %q", tc.command, got, tc.want)
			}
		})
	}
	// Through the shell: the error is dash's, and the line follows it.
	var out, errOut bytes.Buffer
	s := &session{net: net, offline: map[string]bool{"router": true}, opts: Options{
		In: strings.NewReader(""), Command: "/router/for p in a b; do echo $p; done",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	_ = s.shell(context.Background())
	want := "bssh: 1: Syntax error: \"do\" unexpected\n" + offlineHint + "\n"
	if got := errOut.String(); got != want {
		t.Errorf("stderr = %q, want %q", got, want)
	}
}
