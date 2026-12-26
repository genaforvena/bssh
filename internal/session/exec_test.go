package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/interp"
	"mvdan.cc/sh/v3/syntax"

	"github.com/genaforvena/bssh/internal/netfile"
)

// A shell builtin is the shell's own command: it runs in the shell even when
// every machine of the network is remote, so `echo` is not looked for on the
// remote machine and cannot fail with "no command".
func TestBuiltinStaysInShell(t *testing.T) {
	for _, name := range []string{"echo", "cd", "pwd", "printf", "["} {
		if !isBuiltin(name) {
			t.Errorf("%q is a shell builtin", name)
		}
	}
	for _, name := range []string{"ls", "cat", "ssh", "bssh"} {
		if isBuiltin(name) {
			t.Errorf("%q is a program, not a builtin", name)
		}
	}
}

func TestRemoteDir(t *testing.T) {
	// The shell stands on the driver, alpha, which is a member of both
	// networks: one where it is local, one where it is only reachable by SSH.
	net := &netfile.Network{Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	s := &session{net: net}
	var beta, alpha member
	for _, m := range s.members() {
		switch m.name {
		case "beta":
			beta = m
		case "alpha":
			alpha = m
		}
	}

	for _, tc := range []struct {
		dir  string
		m    member
		want string
	}{
		// Under a member's tree: the same path there.
		{"/beta/tmp", beta, "/beta/tmp"},
		{"/alpha/etc", beta, "/alpha/etc"},
		// On the driver, outside every member's tree: reach it at /<driver>.
		{"/home/x", beta, "/alpha/home/x"},
		{"/", beta, "/alpha/"},
		// On the local machine itself: unchanged.
		{"/home/x", alpha, "/home/x"},
	} {
		if got := s.remoteDir(tc.dir, tc.m); got != tc.want {
			t.Errorf("remoteDir(%q, %s) = %q, want %q", tc.dir, tc.m.name, got, tc.want)
		}
	}

	// No local member: there is no /<driver> mount to map into.
	noLocal := &session{net: &netfile.Network{Machines: []netfile.Machine{{Name: "beta", Host: "me@beta", Kind: netfile.SSH}}}}
	if got := noLocal.remoteDir("/home/x", beta); got != "/home/x" {
		t.Errorf("without a local member remoteDir = %q, want unchanged", got)
	}

	// A light member is never joined, so it has no /<driver>: a program under
	// it must not cd into a path that does not exist there (row 10.2). Before,
	// `/<name>/bin/prog` ran with "cd /alpha" and failed on beta.
	lightNet := &netfile.Network{Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.Light},
	}}
	ls := &session{net: lightNet}
	var lightBeta member
	for _, m := range ls.members() {
		if m.name == "beta" {
			lightBeta = m
		}
	}
	for _, dir := range []string{"/home/x", "/", "/beta/etc"} {
		if got := ls.remoteDir(dir, lightBeta); got != dir {
			t.Errorf("remoteDir(%q, light beta) = %q, want unchanged", dir, got)
		}
	}
	// Two members whose mount points nest: /alpha is a directory inside
	// /beta as beta sees this machine (/beta/alpha -> /alpha). A cwd under
	// /alpha is under /beta by prefix too, but the shell is in /alpha's
	// tree: it is on the driver, and saying it is on beta would name the
	// wrong machine. The most specific mount point wins (#525).
	nested := &session{net: &netfile.Network{Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}}
	if m, ok := nested.memberAt("/alpha/home/x"); !ok || m.name != "alpha" {
		t.Errorf("memberAt(/alpha/home/x) = %q, %v; want alpha, true: /alpha is nested inside /beta", m.name, ok)
	}
	if m := nested.currentMachine("/alpha/home/x"); m.name != "alpha" {
		t.Errorf("currentMachine(/alpha/home/x) = %q, want alpha", m.name)
	}
}

// #934: the command on a member must not be lost to a failed cd, and the
// "running on" notice must not claim it ran there when the cd failed. The
// shell's directory is a driver path the member does not have unless this
// machine is mounted back on it; before, `cd /<driver>/... && exec cmd` failed
// after bssh had already said "running on <member>", and the run's status was
// the failed cd's or the command's depending on the shell.
func TestRemoteCommandCdFailure(t *testing.T) {
	dir := t.TempDir()
	stub := filepath.Join(dir, "ssh")
	// The last argument is the remote line; run it in a plain sh standing in
	// for the member's shell, where /beta is / (the member's own tree).
	script := "#!/bin/sh\nfor a in \"$@\"; do last=$a; done\nexec sh -c \"$(printf %s \"$last\" | sed 's#/beta##g')\"\n"
	if err := os.WriteFile(stub, []byte(script), 0o755); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	prog := filepath.Join(dir, "prog")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\necho RAN\n"), 0o700); err != nil { //nolint:gosec // a test program
		t.Fatal(err)
	}
	withLocal := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	noLocal := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	for _, tc := range []struct {
		name, command       string
		net                 *netfile.Network
		wantErr, wantOut    string
		wantRunningOnMember bool
	}{
		// The driver's directory is not on beta: the line says so, the
		// command does not run, and the notice is not printed.
		{
			name: "cd fails", command: "/beta" + prog + "; echo st=$?", net: withLocal,
			wantErr: "cannot cd to /alpha", wantOut: "st=1\n",
		},
		// No local member: there is no /<driver> mapping, the directory is the
		// one as written and exists, so the command runs -- and the notice is
		// printed after it, because it really ran on beta.
		{
			name: "cd succeeds", command: "/beta" + prog, net: noLocal,
			wantOut: "RAN\n", wantRunningOnMember: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: tc.net, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if !strings.Contains(errOut.String(), tc.wantErr) {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.wantErr)
			}
			if got := strings.Contains(errOut.String(), "running on"); got != tc.wantRunningOnMember {
				t.Errorf("running-on notice = %v, want %v: stderr %q", got, tc.wantRunningOnMember, errOut.String())
			}
			if out.String() != tc.wantOut {
				t.Errorf("stdout = %q, want %q", out.String(), tc.wantOut)
			}
		})
	}
}

// The cd error names the directory the member could not enter, which for a
// driver directory is the mapped /<driver>/... path the owner never typed.
// When the mapping changed the path, the message also names their directory,
// so it reads as a path translation and not as a mystery path.
func TestRemoteCommandCdErrorNamesYourDirectory(t *testing.T) {
	m := member{name: "beta", point: "/beta", host: "me@beta"}
	for _, tc := range []struct {
		name, localDir, dir string
		wantYourDir         bool
	}{
		{"mapped", "/tmp", "/alpha/nonexistent-xyz", true},
		{"unchanged", "/nonexistent-xyz", "/nonexistent-xyz", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			line := remoteCommand(tc.localDir, tc.dir, m, []string{"true"}, "", false)
			cmd := exec.Command("sh", "-c", line)
			var errOut bytes.Buffer
			cmd.Stderr = &errOut
			err := cmd.Run()
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() != 1 {
				t.Fatalf("the cd was expected to fail with status 1: %v: %s", err, errOut.String())
			}
			if !strings.Contains(errOut.String(), "cannot cd to "+tc.dir+" on beta") {
				t.Errorf("stderr = %q, want the member's path %q", errOut.String(), tc.dir)
			}
			got := strings.Contains(errOut.String(), "(your directory "+tc.localDir+",")
			if got != tc.wantYourDir {
				t.Errorf("your directory named = %v, want %v: %s", got, tc.wantYourDir, errOut.String())
			}
		})
	}
}

// Row 3.4: a program under one machine's tree run from another machine's
// directory is announced, also when the program's machine is the driver. The
// notice must come from the directory the shell was in, before any cd: on the
// member the cd moves the shell into that member's own tree, where it is
// trivially the current machine, and the notice was lost (the container
// harness row-3.4.sh caught it: /alpha/tmp/tool.sh from /beta/tmp said
// nothing).
func TestDriverCommandFromMemberTreeIsAnnounced(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	s := &session{net: net}
	var errOut bytes.Buffer
	// The shell stands in /beta/tmp and runs a program under /alpha: alpha
	// holds the program and is this machine, so it runs in-process here.
	// /alpha/tmp is a real directory on the driver (the mount point /alpha
	// is this machine's tree), so the program is found there.
	progDir := filepath.Join(t.TempDir(), "tool")
	if err := os.MkdirAll(progDir, 0o755); err != nil { //nolint:gosec // a test directory
		t.Fatal(err)
	}
	prog := filepath.Join(progDir, "tool.sh")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // a test program
		t.Fatal(err)
	}
	ctx := interp.WithHandlerContext(context.Background(), interp.HandlerContext{
		Dir:    "/beta/tmp",
		Env:    expand.ListEnviron("PATH=/usr/bin:/bin"),
		Stderr: &errOut,
	})
	next := func(context.Context, []string) error { return nil }
	_ = s.execHandler(next)(ctx, []string{"/alpha/tmp/tool.sh"})
	if !strings.Contains(errOut.String(), "running on alpha") {
		t.Errorf("stderr = %q, want a running-on alpha notice", errOut.String())
	}
}

// A member written `local` is this machine, whatever the code path: it is
// never handed to ssh as a destination, and a light member beside it keeps its
// own destination. Before, the file's word "local" went to ssh, which failed
// with "Could not resolve hostname local" on every command.
func TestLocalMemberIsNeverSSH(t *testing.T) {
	net := &netfile.Network{Machines: []netfile.Machine{
		{Name: "alpha", Host: "local", Kind: netfile.Local},
		{Name: "phone", Host: "adb:good", Kind: netfile.Light, ADB: "good"},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	s := &session{net: net}
	byName := map[string]member{}
	for _, m := range s.members() {
		byName[m.name] = m
	}
	if m := byName["alpha"]; !m.local() || m.host != "" {
		t.Errorf("a local member: local() = %v, host = %q; want true, empty", m.local(), m.host)
	}
	if m := byName["beta"]; m.local() || m.host != "me@beta" {
		t.Errorf("an ssh member: local() = %v, host = %q; want false, me@beta", m.local(), m.host)
	}
	if m := byName["phone"]; !m.light || m.adb != "good" {
		t.Errorf("a light member: light = %v, adb = %q; want true, good", m.light, m.adb)
	}
}

// A light member sees its own tree at /, so a cwd under /<name> loses the
// prefix, and any other cwd (a driver path it has no mount of) starts at /.
func TestLightDir(t *testing.T) {
	m := member{name: "beta", point: "/beta", host: "me@beta", light: true}
	for _, tc := range []struct{ dir, want string }{
		{"/beta/etc", "/etc"},
		{"/beta", "/"},
		{"/home/x", "/"},
		{"/", "/"},
		{"/beta2/x", "/"}, // a name that only shares the prefix is not beta's
	} {
		if got := m.lightDir(tc.dir); got != tc.want {
			t.Errorf("lightDir(%q) = %q, want %q", tc.dir, got, tc.want)
		}
	}
}

// A vanished machine must not hold the shell (design rule 7): the ssh bssh
// runs to a member carries a bounded keepalive, and a terminal only when the
// command has one.
func TestSSHArgv(t *testing.T) {
	argv := sshArgv("me@beta", true, "exec vi")
	joined := strings.Join(argv, " ")
	for _, want := range []string{"ServerAliveInterval=5", "ServerAliveCountMax=3", "ConnectTimeout=10", "-t"} {
		if !strings.Contains(joined, want) {
			t.Errorf("sshArgv = %q, want %s", joined, want)
		}
	}
	if argv[len(argv)-2] != "me@beta" || argv[len(argv)-1] != "exec vi" {
		t.Errorf("sshArgv = %q, want host then remote command last", joined)
	}
	for _, a := range sshArgv("me@beta", false, "exec cat") {
		if a == "-t" {
			t.Errorf("no terminal was asked for, but sshArgv has -t: %q", strings.Join(argv, " "))
		}
	}
}

// An old member without the user's terminal type gets one it knows, and a
// member that knows the user's keeps it (design: Terminals, row 8.7).
func TestKnownTerm(t *testing.T) {
	point := t.TempDir()
	entry := func(term string) {
		dir := filepath.Join(point, "usr/share/terminfo", string(term[0]))
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, term), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got, ok := knownTerm("", point); ok {
		t.Errorf("knownTerm on an unset TERM: got %q", got)
	}
	// The member knows none of the fallbacks: the user's TERM is left alone.
	if got, ok := knownTerm("tmux-256color", point); ok {
		t.Errorf("knownTerm invented %q for a member that knows no fallback", got)
	}
	entry("xterm")
	if got, ok := knownTerm("tmux-256color", point); !ok || got != "xterm" {
		t.Errorf("knownTerm = %q, %v, want the fallback xterm", got, ok)
	}
	entry("xterm-256color")
	if got, ok := knownTerm("tmux-256color", point); !ok || got != "xterm-256color" {
		t.Errorf("knownTerm = %q, %v, want the most capable fallback", got, ok)
	}
	entry("tmux-256color")
	if got, ok := knownTerm("tmux-256color", point); ok {
		t.Errorf("knownTerm replaced a term the member knows: got %q", got)
	}
}

// A member without the user's terminal type gets a TERM it knows, on the
// exec itself: an assignment at the front of the remote line is a syntax
// error before the cd's `if`, so the command never ran (#1013).
func TestRemoteTermFallbackRuns(t *testing.T) {
	point := t.TempDir()
	// The member knows xterm but not the user's tmux-256color.
	info := filepath.Join(point, "usr/share/terminfo", "x")
	if err := os.MkdirAll(info, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(info, "xterm"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	m := member{name: "beta", point: point, host: "me@beta"}
	line := remoteCommand("/", "/", m, []string{"echo", "RAN"}, "tmux-256color", true)
	if !strings.Contains(line, "TERM='xterm' exec ") {
		t.Errorf("the fallback TERM is not on the exec: %s", line)
	}
	// Run it as the member's shell would: the cd succeeds, the notice is
	// printed, and the command runs with the fallback TERM.
	cmd := exec.Command("sh", "-c", line)
	cmd.Dir = "/"
	cmd.Env = []string{"TERM=tmux-256color"}
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		t.Fatalf("the line did not run: %v: %s", err, errOut.String())
	}
	if out.String() != "RAN\n" {
		t.Errorf("stdout = %q, want RAN: stderr %q", out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "running on beta") {
		t.Errorf("no running-on notice: stderr %q", errOut.String())
	}
}

// A program is often a symlink (busybox: /bin/cat -> /bin/busybox), so a link
// is followed and judged by its target: a link to a program is one, a
// dangling link and a link to a directory are not. The unreadable-link case
// (sshfs refuses readlink) is exercised by tests/harness/row-3.4.sh, where a
// missed member would silently run the command on the driver.
func TestHasExecFileLinks(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "busybox")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	//nolint:gosec // 0700 on a file that is meant to be run
	if err := os.Chmod(target, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "cat")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if !hasExecFile(link) {
		t.Errorf("hasExecFile(%q) = false, want true: the link is a program", link)
	}
	// A readable link follows its target: dangling is not a program, and a
	// link to a directory is not one either.
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "missing"), dangling); err != nil {
		t.Fatal(err)
	}
	if hasExecFile(dangling) {
		t.Errorf("hasExecFile(%q) = true, want false: the target is missing", dangling)
	}
	toDir := filepath.Join(dir, "todir")
	if err := os.Symlink(dir, toDir); err != nil {
		t.Fatal(err)
	}
	if hasExecFile(toDir) {
		t.Errorf("hasExecFile(%q) = true, want false: the target is a directory", toDir)
	}
}

// A COMMAND line is the words joined by bssh, so the outer shell already
// removed the user's quotes: `bssh home sh -c "if ...; then ...; fi"` arrives
// as `sh -c if ...; then ...; fi`, and the parse error is about text the user
// never wrote. When several words were joined, the error also says to quote
// the whole line; a single word or a script has nothing to join, so it does
// not.
func TestCommandParseErrorSaysQuoteTheLine(t *testing.T) {
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{JoinedArgs: 5}}
	_, parseErr := syntax.NewParser().Parse(strings.NewReader("sh -c if true; then echo ok; fi\n"), "bssh")
	if parseErr == nil {
		t.Fatal("the joined line parsed; the test needs a line it cannot")
	}
	err := s.commandParseError(parseErr)
	if !strings.Contains(err.Error(), `Syntax error: "then" unexpected`) {
		t.Errorf("error %q lost the parser's own message", err)
	}
	if !strings.Contains(err.Error(), `quote the whole line: bssh home 'sh -c "..."'`) {
		t.Errorf("error %q does not say to quote the whole line", err)
	}
	s.opts.JoinedArgs = 1
	if err := s.commandParseError(parseErr); !errors.Is(err, parseErr) || err.Error() != parseErr.Error() {
		t.Errorf("one word: error %q, want the parser's error unchanged", err)
	}
	other := errors.New("not a parse error")
	s.opts.JoinedArgs = 5
	if err := s.commandParseError(other); !errors.Is(err, other) || err.Error() != other.Error() {
		t.Errorf("a non-parse error was changed: %q", err)
	}
}

// A joined command line loses inner quotes, so an absolute path meant for a
// member can run on the driver and fail there: the error then names the path
// that runs it on the member instead.
func TestElsewhereHint(t *testing.T) {
	// A member is mounted at /<its name>, so the test member is /tmp and the
	// program lives in a temp dir under it.
	dir, err := os.MkdirTemp("/tmp", "hint")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	s := &session{net: &netfile.Network{Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "tmp", Host: "me@member", Kind: netfile.SSH},
	}}}
	memberPath := filepath.Join(dir, "tool")
	if err := os.WriteFile(memberPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	path := strings.TrimPrefix(memberPath, "/tmp") // as the member sees it
	if got := s.elsewhereHint(path); got != "" {
		t.Errorf("elsewhereHint for a non-executable member file = %q, want none", got)
	}
	// The hint is about a program, so the member file must be executable.
	//nolint:gosec // 0700 on a file that is meant to be run
	if err := os.Chmod(memberPath, 0o700); err != nil {
		t.Fatal(err)
	}
	want := " (/tmp" + path + " runs it on tmp)"
	if got := s.elsewhereHint(path); got != want {
		t.Errorf("elsewhereHint(%q) = %q, want %q", path, got, want)
	}
	// A program is often a symlink: the link is followed, and a dangling
	// one is not a program.
	link := filepath.Join(dir, "linked")
	if err := os.Symlink(memberPath, link); err != nil {
		t.Fatal(err)
	}
	if got, want := s.elsewhereHint(strings.TrimPrefix(link, "/tmp")), " (/tmp"+strings.TrimPrefix(link, "/tmp")+" runs it on tmp)"; got != want {
		t.Errorf("elsewhereHint through a symlink = %q, want %q", got, want)
	}
	dangling := filepath.Join(dir, "dangling")
	if err := os.Symlink(filepath.Join(dir, "missing"), dangling); err != nil {
		t.Fatal(err)
	}
	if got := s.elsewhereHint(strings.TrimPrefix(dangling, "/tmp")); got != "" {
		t.Errorf("elsewhereHint for a dangling link = %q, want none", got)
	}
	// The typed path is named as the member would see it, not with .. or //.
	if got, want := s.elsewhereHint("/"+filepath.Base(dir)+"//./tool"), " (/tmp"+path+" runs it on tmp)"; got != want {
		t.Errorf("elsewhereHint for an unclean path = %q, want %q", got, want)
	}
	// A bare name is found through PATH already; there is no path to name.
	if got := s.elsewhereHint("tool"); got != "" {
		t.Errorf("elsewhereHint for a bare name = %q, want none", got)
	}
}

// A missing program named by a path under a member keeps the `no command`
// wording, also when that member is this machine: the path is under its mount
// point, so it runs here, and it used to fall through to the default handler's
// raw `stat PATH: no such file or directory`, which reads as a missing file
// rather than a missing program (#854).
func TestLocalMemberPathNoCommand(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	for _, tc := range []struct {
		command string
		mounted []string
		wantErr string
	}{
		// /alpha is this machine's mount point, and nothing is there. It is
		// a link to / (row 1.5), so /alpha/x is /x: the line says that and
		// the spelling that works, instead of a bare `no command` (#928).
		{"/alpha/nosuch_xyz; echo st=$?", []string{"/alpha"}, "bssh: \"/alpha/nosuch_xyz\": no command " +
			"(/alpha is / on alpha, so this is /nosuch_xyz, not a program: for a command, cd /alpha and run it, or type its real path)\n"},
		// A shell builtin under /alpha is /alpha's /command: no program
		// anywhere has it, so the line says to run it by itself, not by a
		// path (a /<own>/... path is / on the member, #1096).
		{"/alpha/command -v git; echo st=$?", []string{"/alpha"}, "bssh: \"/alpha/command\": no command " +
			"(/alpha is / on alpha, so this is /command, not a program: command is the shell's own command, so run it by itself (command ...), not by its path)\n"},
		// The base is the first element after /alpha, not the whole tail:
		// /alpha/command/x is /command/x on alpha, and command is still the
		// shell's own, so the line must not name "command/x" as the command
		// (or say nothing when the tail has a slash).
		{"/alpha/command/x; echo st=$?", []string{"/alpha"}, "bssh: \"/alpha/command/x\": no command " +
			"(/alpha is / on alpha, so this is /command/x, not a program: command is the shell's own command, so run it by itself (command ...), not by its path)\n"},

		// Not joined: /alpha is not there, so the line says the path is no
		// program and names the members to stand on (#1091). The rest has a
		// slash, so it is no word to look up and the slash-free spelling is
		// not named: that spelling is a relative path, which says only
		// "check the directory it is in" (DM #1147).
		{"/alpha/nosuch_xyz; echo st=$?", nil, "bssh: \"/alpha/nosuch_xyz\": no command " +
			"(no program at /alpha/nosuch_xyz: a path is not a command here -- cd /<machine> (alpha, beta) and run it there, or run the program by a path under the machine that has it)\n"},
		// A one-element rest is a bare name, so the slash-free reading stays.
		{"/nosuchprogram; echo st=$?", nil, "bssh: \"/nosuchprogram\": no command " +
			"(no program at /nosuchprogram: a path is not a command here -- drop the leading slash to run nosuchprogram, or cd /<machine> (alpha, beta) and run it there)\n"},
		// A path under no member already had the wording, with the hint.
		{"/nosuch_xyz/nosuch_xyz; echo st=$?", nil, "bssh: \"/nosuch_xyz/nosuch_xyz\": no command " +
			"(nosuch_xyz is not a machine of home: it has alpha, beta; bssh show home lists them, and /nosuch_xyz/nosuch_xyz does not exist)\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: net, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			for _, point := range tc.mounted {
				s.shared = append(s.shared, &sharedMount{point: point})
			}
			_ = s.shell(context.Background())
			if got := errOut.String(); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
			if want := "st=127\n"; out.String() != want {
				t.Errorf("stdout = %q, want %q", out.String(), want)
			}
		})
	}
}

func TestPermissionDeniedIs126(t *testing.T) {
	dir := t.TempDir()
	noexec := filepath.Join(dir, "noexec")
	if err := os.WriteFile(noexec, []byte("#!/bin/sh\necho ran\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		command, wantErr string
		want             int
	}{
		{dir + "; echo st=$?", fmt.Sprintf("bssh: %q: Permission denied\n", dir), 126},
		{noexec + "; echo st=$?", fmt.Sprintf("bssh: %q: Permission denied\n", noexec), 126},
		// A missing name keeps `no command` and 127 for the started shell.
		{"nosuch_xyz; echo st=$?", `bssh: "nosuch_xyz": no command`, 127},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if !strings.Contains(errOut.String(), tc.wantErr) {
				t.Errorf("stderr = %q, want %q", errOut.String(), tc.wantErr)
			}
			if want := fmt.Sprintf("st=%d\n", tc.want); out.String() != want {
				t.Errorf("stdout = %q, want %q", out.String(), want)
			}
		})
	}
}

// A relative PATH entry and a name with a slash resolve against the shell's
// current directory, not the directory bssh was started in: `cd sub; ./prog`
// and `cd sub; PATH=.:$PATH; tool` run, as in dash. bssh asked exec.LookPath,
// which uses the process's directory, and hasExec skipped every relative PATH
// entry, so both said `no command` (#860).
func TestRelativeLookupsUseShellDir(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"prog", "tool"} {
		p := filepath.Join(sub, name)
		if err := os.WriteFile(p, []byte("#!/bin/sh\necho "+name+"\n"), 0o700); err != nil { //nolint:gosec // a test program must be executable
			t.Fatal(err)
		}
	}
	// A network without a local member: nothing is found by a member lookup,
	// so the running-here path (LookPathDir) is the one that decides.
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	for _, tc := range []struct{ command, want string }{
		{"cd " + sub + " && ./prog", "prog\n"},
		{"cd " + sub + " && PATH=.:$PATH && tool", "tool\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: net, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if out.String() != tc.want {
				t.Errorf("stdout = %q, want %q (stderr %q)", out.String(), tc.want, errOut.String())
			}
		})
	}
}

// A path under a machine the network does not have is a mistyped name, not a
// missing program: the error names the unknown machine, the ones the network
// has, and the command that lists them. It used to say only `no command`,
// which reads as if /nope/bin/ls were missing on a real machine.
func TestUnknownMachineNamed(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	for _, tc := range []struct {
		command, wantErr string
	}{
		{
			"/nope/bin/ls",
			`bssh: "/nope/bin/ls": no command (nope is not a machine of home: it has alpha, beta; bssh show home lists them, and /nope/bin/ls does not exist)`,
		},
		// A bare name is no machine at all, and the line says where it looked.
		{"nosuch_xyz", `bssh: "nosuch_xyz": no command (no such command "nosuch_xyz", and no such machine "nosuch_xyz", on home: check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)`},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: net, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if got := strings.TrimSpace(errOut.String()); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
		})
	}
}

// A plain path under a name that is no machine of the network says so (#725):
// it used to be the shell's "No such file or directory" for a read, and
// "Directory nonexistent" for a write, about a directory that exists on no
// machine. A path under a member that is known but left out is still
// "is offline", and a real top-level directory (/tmp) is an ordinary path.
func TestUnknownMachinePlainPath(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	if unk := (&session{net: net}).unknownMember("/beta/x"); unk != nil {
		t.Errorf("unknownMember(/beta/x) = %v, want nil for a known member", unk)
	}
	const hint = "nope is not a machine of home: it has alpha, beta; bssh show home lists them"
	const details = hint + ", and %s does not exist"
	for _, tc := range []struct {
		command, wantErr string
		wantOut          string
	}{
		// A command with a path argument leads with the ordinary file error, as
		// any shell words it, and keeps the machine list in parentheses (#1100:
		// "no is not a machine" came first for /no/such/file).
		{"cat /nope/etc/hostname; echo st=$?", "bssh: cat: /nope/etc/hostname: No such file or directory (" +
			hint + ")\n", "st=1\n"},
		// cd reaches the unknown name through the stat handler: it leads with
		// the ordinary error for the path, as any shell words it, then says the
		// name is no machine, with the machine list (#997).
		{"cd /nope/x; echo st=$?", "cd: /nope/x: No such file or directory (" + hint + ")\n", "st=2\n"},
		// A redirect's open error names the machine, lists the others and
		// the command that shows them, as the read line does: `cannot create
		// /me/...: me is not a machine of home` alone named no fix (usage
		// class 0dd75b5e).
		{"echo x > /nope/x; echo st=$?", "bssh: 1: cannot create /nope/x: " + hint + "\n", "st=2\n"},
		{"cat < /nope/x; echo st=$?", "bssh: 1: cannot open /nope/x: " + hint + "\n", "st=2\n"},
		// The program path keeps its no-command wording.
		{"/nope/bin/ls", `bssh: "/nope/bin/ls": no command (` + fmt.Sprintf(details, "/nope/bin/ls") + ")\n", ""},
		// A program word under no machine with an argument: the program's own
		// missing machine is the one fact, never the argument's path blamed as
		// if the file were the problem (DM #1336: `/me/count.sh /me/five.txt`
		// said only `/me/five.txt: No such file or directory`).
		{
			"/nope/count.sh /nope/five.txt; echo st=$?",
			`bssh: "/nope/count.sh": no command (` + hint + `, and /nope/count.sh does not exist)` + "\n", "st=127\n",
		},
		// A bare top-level name with no directory is not this error, and
		// neither is a directory of that name in /.
		{"cat /nosuch_xyz; echo st=$?", "cat: /nosuch_xyz: No such file or directory\n", "st=1\n"},
		// A missing path, or a missing directory with a trailing slash, is the
		// program's own line too: no machine named x or nope exists, and the
		// line is the one a local shell prints.
		{"cat /nope; echo st=$?", "cat: /nope: No such file or directory\n", "st=1\n"},
		{"cat /x/; echo st=$?", "cat: /x/: No such file or directory\n", "st=1\n"},
		{"echo hi > /tmp; echo st=$?", "bssh: 1: cannot create /tmp: Is a directory\n", "st=2\n"},
		// A program that only reads its arguments as text never opens the
		// path, so it runs and splits the string, as it does locally (#1045):
		// the hint is for a program that would fail to find the file.
		{"dirname /nope/x; echo st=$?", "", "/nope\nst=0\n"},
		{"basename /nope/x; echo st=$?", "", "x\nst=0\n"},
		// A shell's words are not paths to open: after -c, the next word is
		// the program text and the rest are $0, $1, ..., and -s reads stdin
		// with the words as parameters. `sh -c 'echo hi' /nope/x.sh` prints hi
		// in every shell; bssh refused it with the machine hint (corpus case
		// sh-script-operand, DM #1296).
		{"sh -c 'echo hi' /nope/x.sh; echo st=$?", "", "hi\nst=0\n"},
		{"sh -c 'echo $0' /nope/x.sh; echo st=$?", "", "/nope/x.sh\nst=0\n"},
		{"sh -c 'exit 3' /nope/x.sh; echo st=$?", "", "st=3\n"},
		{"sh -s /nope/x </dev/null; echo st=$?", "", "st=0\n"},
		// The script word is the shell's own: it opens it, and says so in its
		// wording and status (dash 2), not with bssh's hint and 1.
		{"sh /nope/x.sh 2>/dev/null; echo st=$?", "", "st=2\n"},
		// A program whose first operand is program text, not a path: sed's
		// script and awk's program may hold a member-like /nope/, and the
		// hint must not refuse the command for it. They run as they do
		// locally, on the file operand that follows. A flag's own value is
		// skipped too: -F: is awk's field separator, not a path, so the program
		// after it is still the one skipped.
		{"sed -n /nope/p /etc/hostname; echo st=$?", "", "st=0\n"},
		{"awk /nope/ /etc/hostname; echo st=$?", "", "st=0\n"},
		{"awk -F: /nope/ /etc/passwd; echo st=$?", "", "st=0\n"},
		{"awk -v x=1 /nope/ /etc/hostname; echo st=$?", "", "st=0\n"},
		{"sed -n -e /nope/p /etc/hostname; echo st=$?", "", "st=0\n"},
		// -e gives the program, so the operand after it is still program
		// text, not a path: `sed -e s/x/y/ -e /nope/p` has two scripts, and
		// the first must not hide the second (the owner's shape).
		{"echo a | sed -e s/a/b/ -e /nope/p; echo st=$?", "", "b\nst=0\n"},
		{"echo a | awk -v x=1 /nope/x; echo st=$?", "", "a\nst=0\n"},
		{"grep -e /nope/ /etc/hostname; echo st=$?", "", "st=1\n"},
		// `--` ends the flags, not the words that may be paths: in
		// `grep -- -e /nope/x FILE` grep takes -e as the pattern and
		// opens /nope/x, so the hint names it (GNU grep: "No such file
		// or directory" for /nope/x, rc 2).
		{"grep -- -e /nope/x /etc/hostname; echo st=$?", "bssh: grep: /nope/x: No such file or directory (" + hint + ")\n", "st=1\n"},
		// The first operand after -- is still the pattern when no -e
		// gave one: `grep -- /nope/x FILE` opens nothing named /nope/x.
		{"grep -- /nope/x /etc/hostname; echo st=$?", "", "st=1\n"},
		// -f FILE puts the script in the file, not in the argument: the word
		// after it is an ordinary operand again, and a path there is checked.
		{"sed -n -f /dev/null /nope/x; echo st=$?", "bssh: sed: /nope/x: No such file or directory (nope is not a machine of home: it has alpha, beta; bssh show home lists them)\n", "st=1\n"},
		// -f FILE is itself a path the program opens: grep and sed read the
		// pattern from /nope/x, so the hint names it (GNU grep: "No such
		// file or directory" for /nope/x, rc 2; GNU sed: "couldn't open
		// file", rc 4). --file is its long name.
		{"grep -f /nope/x /etc/hostname; echo st=$?", "bssh: grep: /nope/x: No such file or directory (" + hint + ")\n", "st=1\n"},
		{"grep --file /nope/x /etc/hostname; echo st=$?", "bssh: grep: /nope/x: No such file or directory (" + hint + ")\n", "st=1\n"},
		// The pattern file joined to the flag is a path too: grep opens it
		// (GNU grep: "No such file or directory" for /nope/x, rc 2; bssh
		// refuses before grep runs).
		{"grep -f/nope/x /etc/hostname; echo st=$?", "bssh: grep: /nope/x: No such file or directory (" + hint + ")\n", "st=1\n"},
		{"grep --file=/nope/x /etc/hostname; echo st=$?", "bssh: grep: /nope/x: No such file or directory (" + hint + ")\n", "st=1\n"},
		// -e with its pattern joined is program text, not a path: the word
		// after it is still the file operand (GNU grep: rc 1).
		{"grep -e/nope/ /etc/hostname; echo st=$?", "", "st=1\n"},
		// grep's context count and match limit take a value: `-A 2 /nope/x`
		// has 2 as the count and /nope/x as the pattern, so neither is a
		// path (GNU grep: rc 1, no match, no file error).
		{"grep -A 2 /nope/x /etc/hostname; echo st=$?", "", "st=1\n"},
		{"grep -m 1 /nope/x /etc/hostname; echo st=$?", "", "st=1\n"},
		// The value flag may be clustered after another flag (-iA 2) or given
		// by its long name (--after-context 2): the 2 is still the count.
		{"grep -iA 2 /nope/x /etc/hostname; echo st=$?", "", "st=1\n"},
		{"grep --after-context 2 /nope/x /etc/hostname; echo st=$?", "", "st=1\n"},
		// A value flag repeated by its long name: the second value is program
		// text too, and the first expression must not hide it (GNU sed runs
		// both: b is printed, the second matches nothing).
		{"echo a | sed --expression s/a/b/ --expression /nope/p; echo st=$?", "", "b\nst=0\n"},
		// grep -d takes a directory action (skip, recurse) as its value: with
		// skip, /nope/x is an ordinary missing file and GNU grep prints
		// nothing but rc 1.
		{"grep -d skip /nope/x /etc/hostname; echo st=$?", "", "st=1\n"},
		// A value flag at the end of its word takes the next word whatever it
		// looks like, even another dash word: `grep -A -2` reads -2 as the
		// count. So a member-like word there is grep's value, not a path, and
		// grep itself rejects it (rc 2, "invalid context length argument");
		// bssh must not refuse the command with its machine hint first.
		{"grep -A /nope/x /etc/hostname; echo st=$?", "grep: /nope/x: invalid context length argument\n", "st=2\n"},
		{"grep --max-count /nope/x /etc/hostname; echo st=$?", "grep: invalid max count\n", "st=2\n"},
		// ln -s never opens its target: the link may be made before the
		// target exists, or point at another machine, so a target under
		// an unknown name is not refused (dash makes the link). The link
		// operand, or the directory it goes in, still is a path: a hard
		// link opens its source too, and -s may be clustered or long.
		{"d=$(mktemp -d) && cd $d && ln -s /nope/x l1; echo st=$?; readlink l1; cd /; rm -rf $d", "", "st=0\n/nope/x\n"},
		{"d=$(mktemp -d) && cd $d && ln -sf /nope/x l2; echo st=$?; cd /; rm -rf $d", "", "st=0\n"},
		{"d=$(mktemp -d) && cd $d && ln --symbolic /nope/x l3; echo st=$?; cd /; rm -rf $d", "", "st=0\n"},
		{"ln -s /nope/x /nope/y; echo st=$?", "bssh: ln: /nope/y: No such file or directory (" + hint + ")\n", "st=1\n"},
		{"ln /nope/x h1; echo st=$?", "bssh: ln: /nope/x: No such file or directory (" + hint + ")\n", "st=1\n"},
		{"d=$(mktemp -d) && cd $d && ln -s -- /nope/x l4; echo st=$?; cd /; rm -rf $d", "", "st=0\n"},
		// One operand with -s opens nothing: the link is the target's
		// basename in the current directory, so a target under an unknown
		// name is not refused (dash makes the link). -t DIR makes DIR the
		// only path, every operand being a target.
		{"d=$(mktemp -d) && cd $d && ln -s /nope/x; echo st=$?; readlink x; cd /; rm -rf $d", "", "st=0\n/nope/x\n"},
		{"d=$(mktemp -d) && cd $d && ln -s -t . /nope/x; echo st=$?; readlink x; cd /; rm -rf $d", "", "st=0\n/nope/x\n"},
		// -t DIR is checked as the one path: a missing directory is refused
		// before ln runs, with the machine hint on a path under an unknown
		// name.
		{"ln -s -t /nope/sub /x; echo st=$?", "bssh: ln: /nope/sub: No such file or directory (" + hint + ")\n", "st=1\n"},
		// The directory may be attached to -t, or follow t in a cluster
		// (-st DIR): it is still the one path checked.
		{"ln -s -t/nope/sub /x; echo st=$?", "bssh: ln: /nope/sub: No such file or directory (" + hint + ")\n", "st=1\n"},
		{"ln -s -st/nope/sub /x; echo st=$?", "bssh: ln: /nope/sub: No such file or directory (" + hint + ")\n", "st=1\n"},
		// -S (suffix) takes a value too: the word after it is no operand.
		// The suffix names the backup of an existing destination, so
		// `ln -s -S .bak /nope/x` still makes x (dash: st=0), and the `t`
		// in a joined suffix is not -t.
		{"d=$(mktemp -d) && cd $d && ln -s -S .bak /nope/x; echo st=$?; readlink x; cd /; rm -rf $d", "", "st=0\n/nope/x\n"},
		{"d=$(mktemp -d) && cd $d && ln -s --suffix .bak /nope/x; echo st=$?; readlink x; cd /; rm -rf $d", "", "st=0\n/nope/x\n"},
		{"d=$(mktemp -d) && cd $d && ln -s -S/t /nope/y; echo st=$?; readlink y; cd /; rm -rf $d", "", "st=0\n/nope/y\n"},
		// -S before -t: the suffix word is consumed, and -t's directory
		// is still the one path checked.
		{"ln -s -S .bak -t /nope/sub /x; echo st=$?", "bssh: ln: /nope/sub: No such file or directory (" + hint + ")\n", "st=1\n"},
		// `--` ends the flags, not the operands: the link after it is
		// still the path checked.
		{"ln -s -- /nope/x /nope/y; echo st=$?", "bssh: ln: /nope/y: No such file or directory (" + hint + ")\n", "st=1\n"},
		// A long option may be abbreviated to any unambiguous prefix
		// (GNU getopt_long, which uutils ln follows): --tar is -t, so
		// its directory is the one path checked, and --suff is -S, so
		// its word is no operand.
		{"ln -s --tar /nope/sub /x; echo st=$?", "bssh: ln: /nope/sub: No such file or directory (" + hint + ")\n", "st=1\n"},
		{"d=$(mktemp -d) && cd $d && ln -s --suff .bak /nope/x; echo st=$?; readlink x; cd /; rm -rf $d", "", "st=0\n/nope/x\n"},
		// A long option may carry its value after `=`: the prefix is still
		// resolved, and the value joined to it is the directory or suffix.
		{"ln -s --tar=/nope/sub /x; echo st=$?", "bssh: ln: /nope/sub: No such file or directory (" + hint + ")\n", "st=1\n"},
		{"d=$(mktemp -d) && cd $d && ln -s --suffix=.bak /nope/x; echo st=$?; readlink x; cd /; rm -rf $d", "", "st=0\n/nope/x\n"},
		// --s names both --suffix and --symbolic: not a prefix to resolve,
		// so -s is not known either, and every word stays an operand: the
		// check goes to ln itself, which refuses --s as ambiguous (the link
		// operand is checked first, as for any hard link).
		{"d=$(mktemp -d) && cd $d && ln -s --s .bak /nope/x; echo st=$?; cd /; rm -rf $d", "bssh: ln: /nope/x: No such file or directory (" + hint + ")\n", "st=1\n"},
		// An empty `=` value is still a value: `--suffix=` takes no next word,
		// so .bak is an operand and the check reaches /nope/x.
		{"d=$(mktemp -d) && cd $d && ln -s --suffix= .bak /nope/x; echo st=$?; cd /; rm -rf $d", "bssh: ln: /nope/x: No such file or directory (" + hint + ")\n", "st=1\n"},
		{"d=$(mktemp -d) && cd $d && ln -s --suff= .bak /nope/x; echo st=$?; cd /; rm -rf $d", "bssh: ln: /nope/x: No such file or directory (" + hint + ")\n", "st=1\n"},
		// `--tar=` is the empty directory, so no word is an operand and the
		// hint must not name one. What ln itself does with it differs by
		// version (GNU refuses with "failed to access ''", uutils 0.8 makes
		// the link), so the case asserts only bssh's part: whatever ln
		// prints, it carries no machine hint.
		{"d=$(mktemp -d) && cd $d && ln -s --tar= /nope/sub x 2>&1 | grep -q 'is not a machine' && echo hinted || echo plain; cd /; rm -rf $d", "", "plain\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: net, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if got := errOut.String(); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
			if got := out.String(); got != tc.wantOut {
				t.Errorf("stdout = %q, want %q", got, tc.wantOut)
			}
		})
	}
}

// A bare name that no machine has says so and names the command that lists
// the machines (#871): the owner's `bssh home 'nosuchprogram --version'` got
// only `bssh: "nosuchprogram": no command`, which gives no next step. A path
// is left alone: where it looked is already in it.
func TestMissingProgramNamesTheMachines(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		command string
		offline map[string]bool
		skip    string
		wantErr string
	}{
		{"nosuchprogram --version", nil, "", `bssh: "nosuchprogram": no command (no such command "nosuchprogram", and no such machine "nosuchprogram", on home: check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)` + "\n"},
		// Reported names (DM #1445): missing program / missing machine must each be named.
		{"nosuchprog_xyz_123", nil, "", `bssh: "nosuchprog_xyz_123": no command (no such command "nosuchprog_xyz_123", and no such machine "nosuchprog_xyz_123", on home: check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)` + "\n"},
		// The first word may be a mistyped machine, not a program (`bssh home
		// nosuchmachine uptime`, DM #1358): the line says it is not a command
		// and no such machine.
		{"nosuchmachine uptime", nil, "", `bssh: "nosuchmachine": no command (no such command "nosuchmachine", and no such machine "nosuchmachine", on home: check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)` + "\n"},
		// The hint's own placeholder, typed literally (usage class 0143a4c3,
		// `home PROGRAM -L ...`): a word in capitals is no program and no
		// machine, so the line says it is a placeholder and gives the shape
		// that runs.
		{"PROGRAM -L echo hi", nil, "", `bssh: "PROGRAM": no command (PROGRAM is a placeholder, not a program: type the program's name, e.g. bssh home 'ls -L ...')` + "\n"},
		// beta is offline, so it was never searched: the line must not claim
		// that no machine has it (the member-name branch says the same thing).
		// It still names what to do next, as design.md promises for a missing
		// program (#1080: the owner got only the offline fact), and one
		// machine keeps the singular (#1135: "alpha, beta ... it does not
		// answer" read as if one machine, or as if both had been checked).
		{
			"nosuchprogram --version",
			map[string]bool{"beta": true},
			"",
			`bssh: "nosuchprogram": no command (no such command "nosuchprogram", and no such machine "nosuchprogram", on home: beta was not checked (it does not answer); check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)` + "\n",
		},
		// Two left out: the verbs agree with the list, so nobody reads the
		// line as one machine that did not answer. With every machine left
		// out, `cd /<machine>` is the one command that cannot work, so the
		// line names what does instead (DM #1142: the owner's `bssh home
		// nosuchprogram` got only that advice).
		{
			"nosuchprogram --version",
			map[string]bool{"alpha": true, "beta": true},
			"",
			`bssh: "nosuchprogram": no command (no such command "nosuchprogram", and no such machine "nosuchprogram", on home: alpha, beta were not checked (they do not answer); check the spelling, or run it again once a machine answers; bssh show home lists the machines)` + "\n",
		},
		// A skipped member is not one that does not answer: the line says
		// BSSH_SKIP left it out, and names unsetting it as the fix.
		{
			"nosuchprogram --version",
			map[string]bool{"alpha": true, "beta": true},
			"alpha,beta",
			`bssh: "nosuchprogram": no command (no such command "nosuchprogram", and no such machine "nosuchprogram", on home: alpha (skipped), beta (skipped) were not checked (they were skipped); check the spelling, or unset BSSH_SKIP and run it again; bssh show home lists the machines)` + "\n",
		},
		// One skipped, one dead: the reason is told apart per member.
		{
			"nosuchprogram --version",
			map[string]bool{"alpha": true, "beta": true},
			"beta",
			`bssh: "nosuchprogram": no command (no such command "nosuchprogram", and no such machine "nosuchprogram", on home: alpha, beta (skipped) were not checked (the skipped ones are skipped, the rest do not answer); check the spelling, or unset BSSH_SKIP and run it again; bssh show home lists the machines)` + "\n",
		},
		// The owner's `home 'df -h / | tail -1'` (inside the shell) quoted
		// the whole line: the first word is then a name with spaces, no
		// program and no path, and it got "check the directory it is in".
		// The line names the quotes instead, and the form that keeps the
		// line whole; it is not echoed back, since the caller's shell
		// already expanded it (`$m`, `cd /$m` -> `cd /`), so a copy would
		// run on the driver (the owner's `home '"df ...; done"'`).
		{`'df -h / | tail -1'`, nil, "", `bssh: "df -h / | tail -1": no command (quoted as one name: the shell already parses the line -- drop the outer quotes and pass it once, single-quoted so your shell keeps $names: bssh home '<line>')` + "\n"},
		// A path that is not under a member names the members to stand on
		// and the slash-free spelling (#1091: the owner's /nosuchprogram got
		// the bare line with no next step).
		{"/nosuchprogram", nil, "", `bssh: "/nosuchprogram": no command (no program at /nosuchprogram: a path is not a command here -- drop the leading slash to run nosuchprogram, or cd /<machine> (alpha, beta) and run it there)` + "\n"},
		// A rest with a slash is a relative path, not a word to look up: the
		// slash-free spelling is not offered (DM #1147: "drop the leading
		// slash to run alpha/usr/bin/pwd" then said it is no program either).
		{"/alpha/usr/bin/nosuchprogram", nil, "", `bssh: "/alpha/usr/bin/nosuchprogram": no command (no program at /alpha/usr/bin/nosuchprogram: a path is not a command here -- cd /<machine> (alpha, beta) and run it there, or run the program by a path under the machine that has it)` + "\n"},
		// /<network>/... is not a path either: "drop the leading slash" would
		// name home/... , which the network branch then refuses (a path under
		// a /home directory on the network `home` got both lines).
		{"/home/someone/nosuchscript", nil, "", `bssh: "/home/someone/nosuchscript": no command (no program at /home/someone/nosuchscript: a path is not a command here -- home is the network, not a directory: run the program itself, or cd /<machine> (alpha, beta) and run it there)` + "\n"},
		// A relative path is a path too: the owner's `./bssh-test/count.sh`
		// got the bare line with no next step, while an absolute one names
		// the fix. It is resolved from the shell's directory, so the line
		// names that directory (DM #1230: the owner's bssh-test/hd.sh was
		// one level up from the checkout and the line said only to check).
		{"./nosuchscript", nil, "", `bssh: "./nosuchscript": no command (no program at ./nosuchscript: a path is not a command here -- it is looked up from ` + wd + `: check that directory, or cd /<machine> (alpha, beta) and run it there)` + "\n"},
	} {
		t.Run(fmt.Sprint(tc.command, tc.offline), func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: net, offline: tc.offline, opts: Options{
				In: strings.NewReader(""), Command: tc.command, Skip: tc.skip,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if got := errOut.String(); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
		})
	}
}

// A member's name with one letter wrong is the typo itself (#1100: the
// owner's `alpa uname` got only `no command`). The line names the
// machine meant and what it is, as `cd /<name>` would say it.
func TestNearMissMemberNameIsNamed(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "router", Host: "me@router", Kind: netfile.Light},
	}}
	for _, tc := range []struct {
		command string
		offline map[string]bool
		mounted []string
		wantErr string
	}{
		// Joined and mounted (/alpha is the member's tree): the cd line is
		// the fix.
		{
			"alpa uname -s", nil,
			[]string{"/alpha"},
			`bssh: "alpa": no command (alpa is no machine of home: did you mean alpha? ` +
				"alpha is a machine of home, not a command: `cd /alpha` runs commands there; write files under $HOME there)\n",
		},
		// Offline: the typo is still named, and the member's state says why
		// the command could not run there anyway.
		{
			"routr ls",
			map[string]bool{"router": true},
			nil,
			`bssh: "routr": no command (routr is no machine of home: did you mean router? ` +
				"router is a machine of home, left out of this session: it does not answer now)\n",
		},
		// Two edits from a short name is no typo: the generic line stays.
		{
			"delta", nil, nil,
			`bssh: "delta": no command (no such command "delta", and no such machine "delta", on home: check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)` + "\n",
		},
		// A word far from every name is unchanged too.
		{
			"nosuchprogram", nil, nil,
			`bssh: "nosuchprogram": no command (no such command "nosuchprogram", and no such machine "nosuchprogram", on home: check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)` + "\n",
		},
	} {
		t.Run(fmt.Sprint(tc.command, tc.offline), func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: net, offline: tc.offline, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			for _, point := range tc.mounted {
				s.shared = append(s.shared, &sharedMount{point: point})
			}
			_ = s.shell(context.Background())
			if got := errOut.String(); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
		})
	}
}

// A path under a near miss of a member's name gets the same "did you mean"
// as a bare name (#1100 follow-up): the owner's `cd /mesh-hom` said only
// `can't cd to /mesh-hom` and left the spelling to be compared with a list.
func TestNearMissMemberPathIsNamed(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	const hint = "alpa is not a machine of home: did you mean alpha? it has alpha, beta; bssh show home lists them"
	for _, tc := range []struct{ command, wantErr, wantOut string }{
		{"cd /alpa/x; echo st=$?", "cd: /alpa/x: No such file or directory (" + hint + ")\n", "st=2\n"},
		{"cat /alpa/etc/hostname; echo st=$?", "bssh: cat: /alpa/etc/hostname: No such file or directory (" + hint + ")\n", "st=1\n"},
		// A name far from every member keeps the plain list.
		{"cd /nope/x; echo st=$?", "cd: /nope/x: No such file or directory (nope is not a machine of home: it has alpha, beta; bssh show home lists them)\n", "st=2\n"},
		// A one-element path that is one edit from a member is the same
		// typo: the owner's `cd /mesh-hom` said only "can't cd".
		{"cd /alpa; echo st=$?", "cd: /alpa: No such file or directory (" + hint + ")\n", "st=2\n"},
		// A bare name under / that is no member and no directory anywhere
		// now names the machines too (novice T11: `cd /nomachine` said only
		// "can't cd"); one edit off a member keeps the did-you-mean line.
		{"cd /nope; echo st=$?", "cd: /nope: No such file or directory (nope is not a machine of home: it has alpha, beta; bssh show home lists them)\n", "st=2\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: net, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if got := errOut.String(); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
			if got := out.String(); got != tc.wantOut {
				t.Errorf("stdout = %q, want %q", got, tc.wantOut)
			}
		})
	}
}

// A bare missing name under / is placed as a machine by cd and test, and by
// nothing else (novice T11, DM #1151): `cd /nomachine` said only "can't cd",
// naming no next step. A real top-level directory (/tmp) and a plain file
// stay ordinary, `test -e` stays false, and a program's argument keeps its
// own line: only a directory lookup has the machine question to ask.
func TestBareUnknownMachineIsNamed(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	const hint = "nomachine is not a machine of home: it has alpha, beta; bssh show home lists them"
	for _, tc := range []struct{ command, wantErr, wantOut string }{
		{"cd /nomachine; echo st=$?", "cd: /nomachine: No such file or directory (" + hint + ")\n", "st=2\n"},
		// A near miss keeps its did-you-mean line.
		{"cd /alpa; echo st=$?", "cd: /alpa: No such file or directory (alpa is not a machine of home: did you mean alpha? it has alpha, beta; bssh show home lists them)\n", "st=2\n"},
		// A real top-level directory is an ordinary path.
		{"cd /tmp; echo st=$?", "", "st=0\n"},
		// A missing file of that shape is still the program's own line.
		{"cat /nosuch_xyz; echo st=$?", "cat: /nosuch_xyz: No such file or directory\n", "st=1\n"},
		// test places it as a directory too, but only answers false.
		{"[ -d /nomachine ] && echo yes || echo no", "", "no\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: net, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if got := errOut.String(); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
			if got := out.String(); got != tc.wantOut {
				t.Errorf("stdout = %q, want %q", got, tc.wantOut)
			}
		})
	}
}

// The bare-name line names what a person can do next, not the machine list
// (#1031): a missing program is a spelling problem or one that runs from a
// member's tree, and `bssh show` never finds a program.
func TestMissingProgramHintNamesTheFix(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
	}}
	var out, errOut bytes.Buffer
	s := &session{net: net, opts: Options{
		In: strings.NewReader(""), Command: "nosuchprogram",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	_ = s.shell(context.Background())
	got := errOut.String()
	if !strings.Contains(got, "check the spelling, or cd /<machine> and run it there") {
		t.Errorf("stderr = %q, want the spelling/cd fix", got)
	}
	if strings.Contains(got, "lists them)") {
		t.Errorf("stderr = %q, still offers the machine list as the fix", got)
	}
}

// A word that is exactly a member's name is the machine, not a program:
// `bssh home beta command -v git` used to print only `bssh: "beta": no
// command`, leaving the person to guess how to say "run it on beta". The
// line now names the spelling, but only when that spelling works: /<name>
// is the member's tree once the session mounted it, and a member left out
// of the session says so instead of naming a broken `cd`. A directory of the
// host with the member's name (/home, /tmp) is not the member's tree, so it
// must not be taken for one (#837).
func TestMemberNameIsNotACommand(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "") // the hint's join wording is the owner's outside a wake
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "tmp", Host: ""},
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: "me@beta", Kind: netfile.SSH},
		{Name: "gamma", Host: "me@gamma", Kind: netfile.SSH},
	}}
	for _, tc := range []struct {
		command string
		offline map[string]bool
		mounted []string
		wantErr string
	}{
		{
			// /tmp is on the host, but no mount of the member `tmp` was
			// made: `cd /tmp` stands in the host's /tmp, not on it.
			"tmp command -v git; echo st=$?",
			nil, nil,
			// The machine line, not `no command`: the word is the machine,
			// and a reader who did give a command must not be told they
			// gave none (DM #1364).
			`bssh: "tmp": tmp is a machine of home, but /tmp is not here: ` +
				"run `bssh join home` first, then `cd /tmp` runs commands there\nst=127\n",
		},
		{
			// Not joined: `cd /alpha` would fail too, so the line names the
			// join first (a scratch network of two local members, #832).
			"alpha command -v git; echo st=$?",
			nil, nil,
			`bssh: "alpha": alpha is a machine of home, but /alpha is not here: ` +
				"run `bssh join home` first, then `cd /alpha` runs commands there\nst=127\n",
		},
		{
			// Joined and mounted: /<name> is there, so the `cd` line is the
			// fix.
			"gamma command -v git; echo st=$?",
			nil,
			[]string{"/gamma"},
			`bssh: "gamma": gamma is a machine of home, not a command: ` +
				"`cd /gamma` runs commands there; write files under $HOME there\nst=127\n",
		},
		{
			// Left out of the session: a machine that does not answer now.
			"beta command -v git; echo st=$?",
			map[string]bool{"beta": true},
			nil,
			`bssh: "beta": beta is a machine of home, left out of this session: ` +
				"it does not answer now\nst=127\n",
		},
		// A word that is no member keeps the plain line, plus where it looked.
		{
			"delta; echo st=$?", nil, nil,
			"bssh: \"delta\": no command (no such command \"delta\", and no such machine \"delta\", on home: check the spelling, or cd /<machine> and run it there; bssh show home lists the machines)\nst=127\n",
		},
		// The network's own name, typed as a command: the ssh form in a
		// shell. It is not a member, so the member branch must not catch it.
		{
			"home ls; echo st=$?",
			nil, nil,
			"bssh: \"home\": no command (home is the network, not a command: " +
				"`bssh home ls` runs ls; in a shell run the command itself)\nst=127\n",
		},
		// ssh's form continued past the network: `home/command` is no path
		// (no leading slash), so it used to get only `no command`.
		{
			"home/command -v git; echo st=$?",
			nil, nil,
			`bssh: "home/command": no command (home is the network, not a member: home/command is no path -- run command, or bssh home command to run it there)` + "\nst=127\n",
		},
		// The same shape with a command that is no builtin: `home/true` is the
		// network typed as a directory, and the fix is still the bare word.
		{
			"home/true; echo st=$?",
			nil, nil,
			`bssh: "home/true": no command (home is the network, not a member: home/true is no path -- run true, or bssh home true to run it there)` + "\nst=127\n",
		},
		// ...and with a member's name after it, the member is the fix.
		{
			"home/gamma command -v git; echo st=$?",
			nil, nil,
			`bssh: "home/gamma": no command (gamma is a machine of home, not a path: cd /gamma runs commands there, or bssh home gamma)` + "\nst=127\n",
		},
		// A member's name as the first element of a relative path: the
		// person meant a path on that member (`alpha/hostname`),
		// so the line gives the absolute spelling instead of "check the
		// directory it is in".
		{
			"gamma/hostname; echo st=$?",
			nil,
			[]string{"/gamma"},
			`bssh: "gamma/hostname": no command (gamma is a machine of home, not a directory here: for a path on it, use /gamma/hostname; or cd /gamma and run it there)` + "\nst=127\n",
		},
		// Left out of the session: the path cannot work now, and the line
		// says so rather than naming a broken one.
		{
			"beta/hostname; echo st=$?",
			map[string]bool{"beta": true},
			nil,
			`bssh: "beta/hostname": no command (beta is a machine of home, left out of this session: it does not answer now -- for a path on it, use /beta/hostname once it answers)` + "\nst=127\n",
		},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: net, offline: tc.offline, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			for _, point := range tc.mounted {
				s.shared = append(s.shared, &sharedMount{point: point})
			}
			_ = s.shell(context.Background())
			if got := errOut.String() + out.String(); got != tc.wantErr {
				t.Errorf("stderr+stdout = %q, want %q", got, tc.wantErr)
			}
		})
	}
}

// A dash-leading word after the network is not bssh's flag: bssh's own are
// before the network word. The line must say both what to type instead and
// where the flags do go: the owner tried `home -h`, `home --version` and
// `home -x`, and the old line only offered `sh -c "..."`, which says nothing
// about the help and version flags they wanted.
func TestDashWordAfterNetworkSaysWhereFlagsGo(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha", Host: ""}}}
	// -c is the one word sh takes; for every other word (ssh's -L, -x)
	// naming `sh -c "..."` sent the owner to `sh: Illegal option -L`
	// (DM #1344), so the form names a program placeholder instead.
	// ssh's port forwarding flags have no shell form at all: quoting the
	// line would still fail, so those words must not name one (DM #1365).
	for _, tc := range []struct {
		word string
		want []string
		not  string
	}{
		{"-c", []string{`bssh home 'sh -c "..."'`, "bssh's own flags come before the network", "bssh --help", "bssh --version"}, "bssh has no port forwarding"},
		{"-h", []string{`bssh home 'PROGRAM -h ...'`}, "bssh has no port forwarding"},
		{"--help", []string{`bssh home 'PROGRAM --help ...'`}, "bssh has no port forwarding"},
		{"-v", []string{`bssh home 'PROGRAM -v ...'`}, "bssh has no port forwarding"},
		{"--version", []string{`bssh home 'PROGRAM --version ...'`}, "bssh has no port forwarding"},
		{"-x", []string{`bssh home 'PROGRAM -x ...'`}, "bssh has no port forwarding"},
		{"-L", []string{"bssh has no port forwarding", "ssh's flag"}, "quote the command line"},
		{"-R", []string{"bssh has no port forwarding", "ssh's flag"}, "quote the command line"},
		{"-D", []string{"bssh has no port forwarding", "ssh's flag"}, "quote the command line"},
	} {
		word := tc.word
		var out, errOut bytes.Buffer
		s := &session{net: net, opts: Options{
			In: strings.NewReader(""), Command: word,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		_ = s.shell(context.Background())
		got := errOut.String()
		for _, want := range append([]string{`bssh: "` + word + `": no command`}, tc.want...) {
			if !strings.Contains(got, want) {
				t.Errorf("%s: stderr = %q, want it to contain %q", word, got, want)
			}
		}
		if strings.Contains(got, tc.not) {
			t.Errorf("%s: stderr = %q, want it not to contain %q", word, got, tc.not)
		}
	}
}

// TestMemberNameOnADeadMountSaysUnmount: /<name> that is there but cannot be
// read (a FUSE mount whose commands all stall) is a dead mount, not a light
// member waiting for its first mount. The owner's `home router echo ...` said
// "not mounted yet: `cd /router` takes its mount on first use" while
// `cd /router` answered EIO (2026-12-21), sending them to a command that
// cannot work; the fix is to unmount, as `cd` and show already say (#1177).
func TestMemberNameOnADeadMountSaysUnmount(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "")
	file := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	point := filepath.Join(file, "beta") // a stat under a regular file fails like a dead mount's
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "beta", Host: "me@beta", Kind: netfile.Light},
	}}
	var out, errOut bytes.Buffer
	s := &session{net: net, offline: map[string]bool{}, opts: Options{
		In: strings.NewReader(""), Command: "beta command -v git; echo st=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}, lazy: map[string]*lazyMember{
		"beta": {m: net.Machines[0], point: point},
	}}
	_ = s.shell(context.Background())
	got := errOut.String() + out.String()
	if !strings.Contains(got, "mounted but not answering") || !strings.Contains(got, "unmount") {
		t.Errorf("a member name on a dead mount = %q, want the dead mount line with its unmount", got)
	}
	if strings.Contains(got, "not mounted yet") {
		t.Errorf("a dead mount was called not mounted yet: %q", got)
	}
}

// TestDeadMountOnACommandNamesIt: a command whose path sits on a dead mount
// prints the dead-mount line with the command's name, as the offline line
// does (`bssh: tail: beta is offline`), not a bare `bssh: <reason>` a reader
// cannot tie to what they ran (#1348).
func TestDeadMountOnACommandNamesIt(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "")
	file := filepath.Join(t.TempDir(), "notadir")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	point := filepath.Join(file, "beta")
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "beta", Host: "me@beta", Kind: netfile.Light},
	}}
	var out, errOut bytes.Buffer
	s := &session{net: net, offline: map[string]bool{}, opts: Options{
		In: strings.NewReader(""), Command: "cat " + point + "/x",
		Out: &out, Err: &errOut, Log: io.Discard,
	}, lazy: map[string]*lazyMember{
		"beta": {m: net.Machines[0], point: point},
	}}
	_ = s.shell(context.Background())
	if got, want := errOut.String(), "bssh: cat: beta is mounted but not answering (a dead mount); unmount it: fusermount3 -uz /beta, or restart bssh\n"; got != want {
		t.Errorf("a command on a dead mount = %q, want %q", got, want)
	}
}

// TestNotJoinedHintInWakeNamesOwner: in a mind's wake (BSSH_NO_JOIN=1) bssh
// refuses join, so the not-joined hint of `no command` must not tell the
// reader to run it: it names the owner's act, as show and the session
// preflight already do (#843). Same network as the test above.
func TestNotJoinedHintInWakeNamesOwner(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "1")
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	var out, errOut bytes.Buffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Command: "alpha; echo st=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	_ = s.shell(context.Background())
	got := errOut.String() + out.String()
	want := `bssh: "alpha": alpha is a machine of home, but /alpha is not here: ` +
		"run `bssh join home` (join is the owner's act here, BSSH_NO_JOIN=1: run it from the owner's shell) first, " +
		"then `cd /alpha` runs commands there\nst=127\n"
	if got != want {
		t.Errorf("stderr+stdout = %q, want %q", got, want)
	}
}

// TestCdToUnjoinedMemberNamesJoin: `cd /<name>` is the command the `no
// command` hint itself names as the fix, so when the member is not joined it
// must say join, not dash's bare "can't cd to /<name>" (#1032). A directory of
// the host with the member's name is not the member's tree and keeps dash's
// ordinary wording.
func TestCdToUnjoinedMemberNamesJoin(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "")
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "tmp", Host: ""},
	}}
	for _, tc := range []struct{ command, errOut string }{
		{"cd /alpha; echo st=$?", "cd: /alpha: No such file or directory " +
			"(alpha is not joined: /alpha is not here, so run `bssh join home` first, then `cd /alpha` runs commands there)\n"},
		{"cd /tmp; echo st=$?", ""},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if got := errOut.String(); got != tc.errOut {
				t.Errorf("stderr = %q, want %q", got, tc.errOut)
			}
		})
	}
}

// A program run with an argument under a member whose /<name> is not here
// (join has not run) gets the same join line as `cd /<name>`, not the
// program's bare "No such file or directory": the `no command` hint names
// `cd /<name>` as the fix, so a path under it must say why it fails and what
// makes it work (#1039, from the owner's `ls /me`). The program word and a
// name that is no machine keep their own lines.
func TestProgramArgumentUnderUnjoinedMemberNamesJoin(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "")
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
	}}
	const join = "(alpha is not joined: /alpha is not here, so run `bssh join home` first, then `cd /alpha` runs commands there)"
	for _, tc := range []struct{ command, errOut string }{
		{"ls /alpha/x", "bssh: ls: /alpha/x: No such file or directory " + join + "\n"},
		// The program word is not an argument: it keeps `no command`.
		{"/alpha/nosuchprogram", ""},
		// A name that is no machine keeps its typo line.
		{"ls /nope/x", ""},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if tc.errOut == "" {
				if strings.Contains(errOut.String(), "is not here") {
					t.Errorf("stderr = %q, want no join line", errOut.String())
				}
				return
			}
			if got := errOut.String(); got != tc.errOut {
				t.Errorf("stderr = %q, want %q", got, tc.errOut)
			}
		})
	}
}

// A program that only reads its arguments as text never opens the path, so a
// path under an unjoined member is no reason to fail it: dirname and basename
// split the string, as at HEAD~1, where the argument check did not exist
// (#1045). A program that opens the path still gets the join line.
func TestStringOnlyProgramIgnoresUnjoinedPath(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "")
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
	}}
	for _, tc := range []struct{ command, out string }{
		{"dirname /alpha/x; echo st=$?", "/alpha\nst=0\n"},
		{"basename /alpha/x; echo st=$?", "x\nst=0\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			_ = s.shell(context.Background())
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
			if got := errOut.String(); got != "" {
				t.Errorf("stderr = %q, want none", got)
			}
		})
	}
}

// A member may carry its network's name (row 9.12): the member branch runs
// first, so the word is the machine, not "the network". The name is one no
// directory in / has, so the line is the not-joined one.
func TestMemberNamedLikeItsNetwork(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "") // the hint names a plain join outside a wake
	net := &netfile.Network{Name: "bsshnet", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "bsshnet", Host: ""},
	}}
	var out, errOut bytes.Buffer
	s := &session{net: net, opts: Options{
		In: strings.NewReader(""), Command: "bsshnet; echo st=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	_ = s.shell(context.Background())
	want := `bssh: "bsshnet": bsshnet is a machine of bsshnet, but /bsshnet is not here: ` +
		"run `bssh join bsshnet` first, then `cd /bsshnet` runs commands there\nst=127\n"
	if got := errOut.String() + out.String(); got != want {
		t.Errorf("stderr+stdout = %q, want %q", got, want)
	}
}

// wait on a pid which is not a child is silent and returns 127,
// carrying on as dash does; it used to print bash's message and return 1.
func TestWaitNotChild(t *testing.T) {
	var out, errOut bytes.Buffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""), Command: "wait 999999; echo after rc=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v, want nil", err)
	}
	if got, want := out.String(), "after rc=127\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if got := errOut.String(); got != "" {
		t.Errorf("stderr = %q, want nothing", got)
	}
}

// getopts keeps its scan in dash's OPTIND/optoff pair: a joined group
// advances one letter per call, a write to OPTIND restarts the scan (and a
// non-number is dash's fatal `Illegal number`, status 2), `set --` and shift
// restart it, and a function body starts at 1 and restores the caller's scan.
// Measured against dash 0.5.12; it used to keep one shared scan index.
func TestGetoptsMatchesDash(t *testing.T) {
	for _, tc := range []struct{ command, want string }{
		{"set -- -ab; getopts ab o; echo $o:$OPTIND; getopts ab o; echo $o:$OPTIND", "a:2\nb:2\n"},
		{"set -- -ab; OPTIND=99; getopts ab o; echo $o:$OPTIND", "a:2\n"},
		{"set -- -a x; getopts a o; echo top=$o:$OPTIND; f() { getopts a o; echo in=$o:$OPTIND; }; f; getopts a o; echo after=$o:$OPTIND", "top=a:2\nin=?:1\nafter=?:2\n"},
		{"set -- -a x; getopts a o; set -- -b y; getopts b o; echo $o:$OPTIND", "b:2\n"},
		{"set -- -e -f; getopts ef o; echo $o:$OPTIND; shift; getopts ef o; echo $o:$OPTIND", "e:2\nf:2\n"},
		{"set -- -x; getopts ab o; echo st=$? o=$o", "st=0 o=?\n"},
		// A write to OPTIND with a value which is not dash's number() is
		// fatal, and the scan restarts after a prefix assignment; the
		// messages are checked in TestOptindErrorsMatchDash.
		{"OPTIND=2; set -- -a x; OPTIND=1 true; getopts a o; echo $o:$OPTIND", "?:2\n"},
		{"OPTIND=3; set -- -a x; OPTIND=1 :; getopts a o; echo $o:$OPTIND", "a:2\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		err := s.shell(context.Background())
		if got := out.String(); got != tc.want {
			t.Errorf("%q: stdout = %q, want %q", tc.command, got, tc.want)
		}
		if code := func() int {
			if ss, ok := err.(interface{ ExitCode() int }); ok {
				return ss.ExitCode()
			}
			return 0
		}(); (tc.want == "" && code != 2) || (tc.want != "" && code != 0) {
			t.Errorf("%q: exit = %d", tc.command, code)
		}
	}
}

// TestGetoptsUsageMatchesDash: getopts with fewer than two operands is dash's
// `getopts: Usage: getopts optstring var [arg...]`, status 2 for that command
// but not fatal to the script. bssh said `getopts: usage: getopts optstring
// name [arg ...]` (measured against dash 0.5.12).
func TestGetoptsUsageMatchesDash(t *testing.T) {
	for _, command := range []string{"getopts", "getopts a"} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: command + "; echo after=$?",
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Errorf("%q: shell = %v, want no fatal error", command, err)
		}
		if got, want := errOut.String(), "bssh: 1: getopts: Usage: getopts optstring var [arg...]\n"; got != want {
			t.Errorf("%q: stderr = %q, want %q", command, got, want)
		}
		if got, want := out.String(), "after=2\n"; got != want {
			t.Errorf("%q: stdout = %q, want %q", command, got, want)
		}
	}
}

// shift past the last parameter is fatal with status 2, like dash, and does
// not touch the parameters; it used to exit 1 silently. A negative count is
// an illegal number, also status 2, as is anything dash's decimal parse of an
// int32 rejects: a word, a huge number, an empty one. The operand is echoed
// as typed, so `shift x` and `shift -- 5` used to say "usage: shift [n]".
func TestShiftOutOfRange(t *testing.T) {
	for _, tc := range []struct{ command, wantErr string }{
		{"set a b; shift 5; echo after", "can't shift that many"},
		{"set a b; shift -1; echo after", "Illegal number: -1"},
		{"set a b; shift x; echo after", "Illegal number: x"},
		{"set a b; shift -- 5; echo after", "Illegal number: --"},
		{"set a b; shift 2147483648; echo after", "Illegal number: 2147483648"},
		{"set a b; shift ''; echo after", "Illegal number: "},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		err := s.shell(context.Background())
		var want int
		if ss, ok := err.(interface{ ExitCode() int }); ok {
			want = ss.ExitCode()
		} else if err != nil {
			t.Fatalf("%q: shell = %v, want an exit status", tc.command, err)
		}
		if want != 2 {
			t.Errorf("%q: exit = %d, want 2", tc.command, want)
		}
		if out.Len() != 0 {
			t.Errorf("%q: stdout = %q, want nothing after a fatal shift", tc.command, out.String())
		}
		if !strings.Contains(errOut.String(), tc.wantErr) {
			t.Errorf("%q: stderr = %q, want %q", tc.command, errOut.String(), tc.wantErr)
		}
	}
}

// A write to OPTIND with a value which is not dash's number() is dash's
// fatal `Illegal number`, status 2: a plain assignment, a command prefix, a
// declaration builtin (which names itself) and unset (which reads the
// variable back as empty) all report it, name the line, keep the old value,
// abandon the rest of the line, and exit a script. A read-only OPTIND fails
// as read only first. Measured against dash 0.5.12, which in a -c command
// names itself ("dash: 1:"), as bssh does ("bssh: 1:"). bssh used to exit 1
// with no prefix, `local OPTIND=x` did nothing and `unset OPTIND` succeeded.
func TestOptindErrorsMatchDash(t *testing.T) {
	for _, tc := range []struct{ command, wantErr string }{
		{"OPTIND=2\nOPTIND=x\necho after", "bssh: 2: Illegal number: x"},
		{"OPTIND=x true\necho after", "bssh: 1: Illegal number: x"},
		{"OPTIND=x :\necho after", "bssh: 1: Illegal number: x"},
		{"export OPTIND=x\necho after", "bssh: 1: export: Illegal number: x"},
		{"f() {\n local OPTIND=x\n}\nOPTIND=2\nf\necho after", "bssh: 2: local: Illegal number: x"},
		{"OPTIND=2\nunset OPTIND\necho after", "bssh: 2: unset: Illegal number: "},
		{"unset OPTIND\necho after", "bssh: 1: unset: Illegal number: "},
		{"readonly OPTIND\nunset OPTIND\necho after", "bssh: 2: unset: OPTIND: is read only"},
		{"readonly OPTIND\nOPTIND=x\necho after", "bssh: 2: OPTIND: is read only"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		err := s.shell(context.Background())
		code := 0
		if ss, ok := err.(interface{ ExitCode() int }); ok {
			code = ss.ExitCode()
		} else if err != nil {
			t.Fatalf("%q: shell = %v, want an exit status", tc.command, err)
		}
		if code != 2 {
			t.Errorf("%q: exit = %d, want 2", tc.command, code)
		}
		if out.Len() != 0 {
			t.Errorf("%q: stdout = %q, want nothing after a fatal error", tc.command, out.String())
		}
		if got, want := errOut.String(), tc.wantErr+"\n"; got != want {
			t.Errorf("%q: stderr = %q, want %q", tc.command, got, want)
		}
	}
}

// fullWriter accepts the open and fails every write with ENOSPC, as
// /dev/full does. The shell's stderr is a separate buffer, so only its
// output is lost.
type fullWriter struct{}

func (fullWriter) Write([]byte) (int, error) { return 0, syscall.ENOSPC }

// A builtin's write that fails after the open is the builtin's error: dash
// prints "NAME: I/O error" and exits 1. Each command's last builtin writes
// once, so the count of messages is the count of builtins that tried. bssh
// dropped the error and reported success; see
// tests/corpus/known-divergence/write-errors-lost.sh.
func TestBuiltinWriteErrorFailsTheBuiltin(t *testing.T) {
	for _, tc := range []struct {
		command, wantErr string
		wantStatus       int
	}{
		{"echo hi", "echo: I/O error\n", 1},
		{"printf x", "printf: I/O error\n", 1},
		// The error belongs to the builtin that made it: echo is 1, and
		// pwd, whose write also fails, is 1 on its own.
		{"echo hi; pwd", "echo: I/O error\nbssh: 1: pwd: I/O error\n", 1},
		// A failure already reported keeps its status and its one message.
		{`printf "%z"`, "printf: %z: invalid directive\n", 2},
	} {
		var errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: fullWriter{}, Err: &errOut, Log: io.Discard,
		}}
		err := s.shell(context.Background())
		var status int
		if ee, ok := err.(interface{ ExitCode() int }); ok {
			status = ee.ExitCode()
		} else if err != nil {
			t.Fatalf("%q: shell = %v, want an exit status", tc.command, err)
		}
		if status != tc.wantStatus {
			t.Errorf("%q: exit = %d, want %d", tc.command, status, tc.wantStatus)
		}
		if got := errOut.String(); !strings.HasSuffix(got, tc.wantErr) {
			t.Errorf("%q: stderr = %q, want it to end with %q", tc.command, got, tc.wantErr)
		}
	}
}

// A builtin writing into a pipe whose reader exited first gets EPIPE, and
// dash reports nothing: `echo hi | false` is silent and succeeds. bssh
// printed "echo: I/O error" there (found 2026-12-17 while checking the
// arithmetic-fatal scope), and a closed descriptor must still be an error
// (TestExecClosedStdoutFailsLaterWrites).
func TestBrokenPipeWriteIsNotAnError(t *testing.T) {
	for _, tc := range []struct {
		command string
		code    int
	}{
		// The pipeline's status is its last element's, as in dash; the
		// write into the broken pipe is not an error.
		{"echo hi | false", 1},
		{"{ echo hi; } | true", 0},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		err := s.shell(context.Background())
		var status ExitStatus
		switch {
		case tc.code == 0 && err != nil:
			t.Errorf("%q: shell = %v, want no error", tc.command, err)
		case tc.code != 0 && (!errors.As(err, &status) || status.ExitCode() != tc.code):
			t.Errorf("%q: shell = %v, want exit status %d", tc.command, err, tc.code)
		}
		if got := errOut.String(); got != "" {
			t.Errorf("%q: stderr = %q, want none", tc.command, got)
		}
	}
}

// `exec 1>&-` closes the shell's stdout for good: dash then fails every
// later builtin write ("echo: I/O error", the last command's status) instead
// of silently discarding it. A plain `echo x >&-` is only that one command,
// and the stream comes back after it.
func TestExecClosedStdoutFailsLaterWrites(t *testing.T) {
	for _, tc := range []struct {
		command, wantOut, wantErr string
		wantStatus                int
	}{
		{"exec 1>&-\necho x\n", "", "echo: I/O error\n", 1},
		// The redirection is undone after the command: the next echo writes.
		{"echo x >&-\necho visible\n", "visible\n", "echo: I/O error\n", 0},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		err := s.shell(context.Background())
		var status int
		if ee, ok := err.(interface{ ExitCode() int }); ok {
			status = ee.ExitCode()
		} else if err != nil {
			t.Fatalf("%q: shell = %v, want an exit status", tc.command, err)
		}
		if status != tc.wantStatus {
			t.Errorf("%q: exit = %d, want %d", tc.command, status, tc.wantStatus)
		}
		if got := out.String(); got != tc.wantOut {
			t.Errorf("%q: stdout = %q, want %q", tc.command, got, tc.wantOut)
		}
		if got := errOut.String(); !strings.HasSuffix(got, tc.wantErr) {
			t.Errorf("%q: stderr = %q, want it to end with %q", tc.command, got, tc.wantErr)
		}
	}
}

// shift reads its count as dash does: only the first operand counts (the rest
// are ignored, so `shift 1 2` shifts by 1) and spaces around it are allowed.
// It used to say "usage: shift [n]" for both.
func TestShiftCount(t *testing.T) {
	for _, tc := range []struct{ command, out string }{
		{"set a b c; shift 1 2; echo $# $1", "2 b\n"},
		{"set a b c; shift ' 2 '; echo $# $1", "1 c\n"},
		{"set a b c; shift +1; echo $# $1", "2 b\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v, want nil", tc.command, err)
		}
		if out.String() != tc.out {
			t.Errorf("%q: stdout = %q, want %q", tc.command, out.String(), tc.out)
		}
	}
}

// break and continue read their count like dash, inside a loop or out:
// only the first operand counts, an illegal count is fatal with 2, and a
// valid count outside a loop is a silent no-op. Outside a loop bssh used
// to warn "is only useful in a loop" and never validate the count, so
// `break 0` carried on with status 0.
func TestBreakCount(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command, out, wantErr string
		code                        int
	}{
		{"two operands", "for a in 1 2; do break 1 2; echo never; done\necho $?", "0\n", "", 0},
		{"zero in loop", "for a in 1 2; do break 0; echo never; done", "", "break: Illegal number: 0\n", 2},
		{"negative continue", "for a in 1 2; do continue -1; done", "", "continue: Illegal number: -1\n", 2},
		{"word in loop", "for a in 1 2; do break x; done", "", "break: Illegal number: x\n", 2},
		{"zero outside loop", "break 0\necho after", "", "break: Illegal number: 0\n", 2},
		{"word in function", "f() { break x; echo in; }; f\necho end", "", "break: Illegal number: x\n", 2},
		{"bare outside loop", "echo before\nbreak\necho after", "before\nafter\n", "", 0},
		{"count outside loop", "break 3\necho after", "after\n", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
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
			if got := errOut.String(); !strings.HasSuffix(got, tc.wantErr) {
				t.Errorf("stderr = %q, want it to end with %q", got, tc.wantErr)
			}
		})
	}
}

// TestWhileLeavesOnReturnAndExit: a `return` or `exit` in a while loop's
// condition or body leaves the function or shell with its own status, as
// dash does; only an ordinary failing condition ends the loop with the
// last body status, and break leaves 0. bssh set the loop's status to the
// last body's, so `f() { while :; do return 3; done; }` left 0, and a
// condition returning an error with code 0 made Run panic
// ("non-nil exitStatus.err but a zero exitStatus.code"). Measured with
// dash 0.5.12.
func TestWhileLeavesOnReturnAndExit(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command, out string
		code               int
	}{
		{"return in body", "f() { while :; do return 3; done; }; f; echo st=$?", "st=3\n", 0},
		{"return in condition", "while return 3; do :; done\necho st=$?", "", 3},
		{"exit in body", "while :; do exit 4; done\necho after", "", 4},
		{"failing condition", "while nosuchcmd; do :; done\necho st=$?", "st=0\n", 0},
		{"break", "while :; do break; done\necho st=$?", "st=0\n", 0},
		{"last body status", "i=0; while [ $i -lt 1 ]; do i=1; false; done; echo st=$?", "st=1\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
		})
	}
}

// A read-only variable and `local` outside a function say what dash says
// ("x: is read only", "local: not in a function"), and, as in a script,
// the error is fatal with status 2: the rest of the program does not run.
// A read-only variable still fails the read builtin without ending the
// shell, as dash carries on there.
func TestReadOnlyAndLocalMessages(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command, wantErr, wantOut string
		code                            int
	}{
		{"readonly assign", "readonly x=1\nx=2\necho after", "bssh: 2: x: is read only\n", "", 2},
		{"readonly unset", "readonly x=1\nunset x\necho after", "bssh: 2: unset: x: is read only\n", "", 2},
		{"readonly export", "readonly x=1\nexport x=2\necho after", "bssh: 2: export: x: is read only\n", "", 2},
		{"readonly readonly", "readonly x=1\nreadonly x=2\necho after", "bssh: 2: readonly: x: is read only\n", "", 2},
		{"readonly read", "readonly x=1\nread x\necho st=$?", "bssh: 2: read: x: is read only\n", "st=2\n", 0},
		{"readonly read from stdin", "readonly x=1\nread x y\necho st=$?", "bssh: 2: read: x: is read only\n", "st=2\n", 0},
		{"readonly cd", "readonly PWD\ncd /tmp\necho st=$?", "bssh: 2: cd: PWD: is read only\n", "st=2\n", 0},
		{"local outside a function", "local x=1\necho after", "bssh: 1: local: not in a function\n", "", 2},
		// dash lets a naked `local x` shadow a read-only x with a
		// read-only copy of its value, but `local x=2` over it is the
		// same fatal error as an assignment.
		{"local shadows readonly", "readonly x=1\nf() { local x; echo in=$x; }\nf\necho after", "", "in=1\nafter\n", 0},
		{"local assigns readonly", "readonly x=1\nf() { local x=2; echo in=$x; }\nf\necho after", "bssh: 2: local: x: is read only\n", "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
			if got := errOut.String(); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
			if got := out.String(); got != tc.wantOut {
				t.Errorf("stdout = %q, want %q", got, tc.wantOut)
			}
		})
	}
}

// unset reads one option string as dash does: -v and -f are flags and the
// last wins, so `unset -v -f f` unsets the function f, not both; -n does not
// exist, and a bad option is "Illegal option -Z", fatal with status 2. It
// used to keep bash's separate -v/-f (-v -f was "cannot simultaneously
// unset a function and a variable"), take -n, and say `invalid option "-Z"`.
func TestUnsetOptionsMatchDash(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct {
		name, command, wantErr, wantOut string
		code                            int
	}{
		{"bad option", "unset -Z\necho after", "bssh: 1: unset: Illegal option -Z\n", "", 2},
		{"no minus n", "unset -n x\necho after", "bssh: 1: unset: Illegal option -n\n", "", 2},
		{
			"last flag wins",
			"x=1\nf() { :; }\nunset -v -f f\necho \"x=${x-unset}\"\ntype f\necho after",
			"", "x=1\nf: not found\nafter\n", 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
			if got := errOut.String(); got != tc.wantErr {
				t.Errorf("stderr = %q, want %q", got, tc.wantErr)
			}
			if got := out.String(); got != tc.wantOut {
				t.Errorf("stdout = %q, want %q", got, tc.wantOut)
			}
		})
	}
}

// A bare `return` keeps the status of the last command, as in sh (dash,
// bash --posix, ash); it used to return 0. An explicit status still wins.
func TestReturnBareStatus(t *testing.T) {
	for _, tc := range []struct{ command, want string }{
		{"f() { false; return; }; f; echo rc=$?", "rc=1\n"},
		{"f() { true; return; }; f; echo rc=$?", "rc=0\n"},
		{"f() { false; return 3; }; f; echo rc=$?", "rc=3\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v, want nil", tc.command, err)
		}
		if got := out.String(); got != tc.want {
			t.Errorf("%q: stdout = %q, want %q", tc.command, got, tc.want)
		}
	}
}

// A top-level `return` ends the script with its status, as dash does: POSIX
// leaves it unspecified, and bash --posix reports an error instead. bssh used
// to say "return: can only be done from a func or sourced script" and exit 1.
// A bare one keeps the last status, a bad count is still "Illegal number"
// (2), and a second operand is ignored, as dash ignores it.
func TestTopLevelReturnEndsScript(t *testing.T) {
	for _, tc := range []struct {
		command, wantOut, wantErr string
		code                      int
	}{
		{"return", "", "", 0},
		{"return 3; echo after", "", "", 3},
		{"false; return", "", "", 1},
		{"return x; echo after", "", "return: Illegal number: x\n", 2},
		{"return 1 2; echo after", "", "", 1},
		{"echo a; return 5; echo b", "a\n", "", 5},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		var status ExitStatus
		err := s.shell(context.Background())
		switch {
		case tc.code == 0:
			if err != nil {
				t.Fatalf("%q: shell = %v, want nil", tc.command, err)
			}
		case !errors.As(err, &status) || status.ExitCode() != tc.code:
			t.Fatalf("%q: shell = %v, want exit status %d", tc.command, err, tc.code)
		}
		if got := out.String(); got != tc.wantOut {
			t.Errorf("%q: stdout = %q, want %q", tc.command, got, tc.wantOut)
		}
		if got := errOut.String(); !strings.HasSuffix(got, tc.wantErr) {
			t.Errorf("%q: stderr = %q, want it to end with %q", tc.command, got, tc.wantErr)
		}
	}
}

// read takes dash's options only: -r and -p (the prompt, written only when
// stdin is a terminal), every other option is Illegal with status 2, and -p
// without a variable is "arg count". bash's -s, -a, -n, -N, -d and -t are
// rejected, as dash rejects them.
func TestReadOptionsMatchDash(t *testing.T) {
	for _, tc := range []struct{ command, errOut, out string }{
		{"read -p 'p: ' x; echo \"[$x]\"", "", "[val]\n"},
		{"read -r x; echo \"[$x]\"", "", "[val]\n"},
		{"read -p", "bssh: 1: read: No arg for -p option\n", ""},
		{"read -p P", "bssh: 1: read: arg count\n", ""},
		{"read -s x", "bssh: 1: read: Illegal option -s\n", ""},
		{"read -a x", "bssh: 1: read: Illegal option -a\n", ""},
		{"read -n 1 x", "bssh: 1: read: Illegal option -n\n", ""},
		{"read -t 1 x", "bssh: 1: read: Illegal option -t\n", ""},
		{"read -p P -- x; echo \"[$x]\"", "", "[val]\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
				In: strings.NewReader("val\n"), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			var status ExitStatus
			err := s.shell(context.Background())
			if tc.errOut == "" {
				if err != nil {
					t.Fatalf("shell = %v, want nil", err)
				}
			} else if !errors.As(err, &status) || status.ExitCode() != 2 {
				t.Fatalf("shell = %v, want exit status 2", err)
			}
			if got := errOut.String(); got != tc.errOut {
				t.Errorf("stderr = %q, want %q", got, tc.errOut)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// POSIX gives [ and test the escaped string comparisons \< and \>: [ a \< b ]
// is true because "a" sorts before "b". They used to fail with "not a valid
// test operator" and status 2, as dash accepts them.
func TestTestAngleCompare(t *testing.T) {
	for _, tc := range []struct{ command, want string }{
		{`[ a \< b ] && echo lt`, "lt\n"},
		{`[ b \< a ] || echo not-lt`, "not-lt\n"},
		{`[ b \> a ] && echo gt`, "gt\n"},
		{`test a \< c && echo test-lt`, "test-lt\n"},
		// A string comparison, not a number: "10" sorts before "2".
		{`[ 10 \< 2 ] && echo string-lt`, "string-lt\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v, want nil", tc.command, err)
		}
		if got := out.String(); got != tc.want {
			t.Errorf("%q: stdout = %q, want %q (stderr %q)", tc.command, got, tc.want, errOut.String())
		}
	}
}

// A four-argument [ or test whose operator is not -a, -o, ! or ( is an
// error in sh: "[: ARG: unexpected operator", status 2, where ARG is the
// last word the expression read, as in dash: [ a = b = c ] names b, and
// [ a b c ] names a. It used to panic on a chained comparison and to name
// the word after that one.
// bssh prefixes its messages with the script and line, as sh does, and names
// the builtin, "[", as dash does, not the statement's position.
func TestTestFourArgs(t *testing.T) {
	for _, tc := range []struct{ command, wantErr string }{
		{`[ a = b = c ]; echo rc=$?`, ": b: unexpected operator"},
		{`[ ! a = b = c ]; echo rc=$?`, ": b: unexpected operator"},
		{`[ a \< b = c ]; echo rc=$?`, ": b: unexpected operator"},
		{`[ a b c ]; echo rc=$?`, "bssh: 1: [: a: unexpected operator"},
		{`[ a = b x ]; echo rc=$?`, ": b: unexpected operator"},
		{`[ a -a b c ]; echo rc=$?`, ": b: unexpected operator"},
		{`[ -e a = b ]; echo rc=$?`, ": a: unexpected operator"},
		{`test a = b = c; echo rc=$?`, "bssh: 1: test: b: unexpected operator"},
		// dash has no unary -v, -R, -N or -o: it reads -v as a word.
		{`[ -v x ]; echo rc=$?`, "bssh: 1: [: -v: unexpected operator"},
		{`[ -N x ]; echo rc=$?`, ": -N: unexpected operator"},
		// A three-argument test is not an error: it compares the words.
		{`[ a = b ]; echo rc=$?`, ""},
		// -a and -o keep their operands, so these are ordinary tests.
		{`[ a -a b = c ]; echo rc=$?`, ""},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v, want nil", tc.command, err)
		}
		want := "rc=1\n"
		if tc.wantErr != "" {
			want = "rc=2\n"
		}
		if got := out.String(); got != want {
			t.Errorf("%q: stdout = %q, want %q (stderr %q)", tc.command, got, want, errOut.String())
		}
		if !strings.Contains(errOut.String(), tc.wantErr) {
			t.Errorf("%q: stderr = %q, want %q", tc.command, errOut.String(), tc.wantErr)
		}
	}
}

// Two-argument [ and test, as dash 0.5.12 reads them: [ ! W ] is W empty,
// [ OP W ] with a unary OP is that test of W, and [ A B ] with anything else
// names A in "[: A: unexpected operator" unless B is a binary operator (but
// -a/-o), where it is "[: B: argument expected". -a and -o are operators,
// never unary tests: [ a -a ] is a AND (missing), rc 1; [ a -o ] is a OR
// (missing), rc 0. dash has no unary -v, -R or -N.
func TestTestTwoArgs(t *testing.T) {
	for _, tc := range []struct {
		command, wantErr, want string
	}{
		{`[ a b ]; echo rc=$?`, ": a: unexpected operator", "rc=2\n"},
		{`[ -q x ]; echo rc=$?`, ": -q: unexpected operator", "rc=2\n"},
		{`[ -a b ]; echo rc=$?`, ": -a: unexpected operator", "rc=2\n"},
		{`[ -o b ]; echo rc=$?`, ": -o: unexpected operator", "rc=2\n"},
		{`[ -v x ]; echo rc=$?`, ": -v: unexpected operator", "rc=2\n"},
		{`[ -R x ]; echo rc=$?`, ": -R: unexpected operator", "rc=2\n"},
		{`[ -N x ]; echo rc=$?`, ": -N: unexpected operator", "rc=2\n"},
		{`[ = x ]; echo rc=$?`, ": =: unexpected operator", "rc=2\n"},
		// A missing right operand of a binary operator names the operator.
		{`[ a = ]; echo rc=$?`, ": =: argument expected", "rc=2\n"},
		{`[ a -eq ]; echo rc=$?`, ": -eq: argument expected", "rc=2\n"},
		{`[ a -nt ]; echo rc=$?`, ": -nt: argument expected", "rc=2\n"},
		{`[ -a = ]; echo rc=$?`, ": =: argument expected", "rc=2\n"},
		// -a and -o with no operands are a AND/OR of nothing.
		{`[ a -a ]; echo rc=$?`, "", "rc=1\n"},
		{`[ a -o ]; echo rc=$?`, "", "rc=0\n"},
		{`[ "" -o ]; echo rc=$?`, "", "rc=1\n"},
		// An empty first word is named by nothing: dash's message for
		// [ "" a ] is "[: unexpected operator", not "[: : unexpected
		// operator"; a non-empty one is still named.
		{`[ "" a ]; echo rc=$?`, "[: unexpected operator", "rc=2\n"},
		{`[ "" "" ]; echo rc=$?`, "[: unexpected operator", "rc=2\n"},
		{`test "" -e; echo rc=$?`, "test: unexpected operator", "rc=2\n"},
		{`[ -a -o ]; echo rc=$?`, "", "rc=0\n"},
		// A leading "(" with one word after it is an expression: dash
		// wants the closing ")" (alone it is a false test, rc 1), not an
		// "unexpected operator" on the "(".
		{`[ \( a ]; echo rc=$?`, ": closing paren expected", "rc=2\n"},
		{`[ \( \) ]; echo rc=$?`, "", "rc=1\n"},
		{`test \( a ; echo rc=$?`, "test: closing paren expected", "rc=2\n"},
		// Ordinary two-argument tests keep working (status is the test's own).
		{`[ -e / ]; echo rc=$?`, "", "rc=0\n"},
		{`[ -n x ]; echo rc=$?`, "", "rc=0\n"},
		{`[ ! x ]; echo rc=$?`, "", "rc=1\n"},
		{`[ ! "" ]; echo rc=$?`, "", "rc=0\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v, want nil", tc.command, err)
		}
		if got := out.String(); got != tc.want {
			t.Errorf("%q: stdout = %q, want %q (stderr %q)", tc.command, got, tc.want, errOut.String())
		}
		if !strings.Contains(errOut.String(), tc.wantErr) {
			t.Errorf("%q: stderr = %q, want %q", tc.command, errOut.String(), tc.wantErr)
		}
	}
}

// One argument to [ or test is a plain test of that word, as dash reads it:
// a non-empty word is true, even "(" or ")", which made the expression
// parser error before; an empty one is false.
func TestTestOneArg(t *testing.T) {
	for _, tc := range []struct{ command, want string }{
		{`[ x ]; echo rc=$?`, "rc=0\n"},
		{`[ "" ]; echo rc=$?`, "rc=1\n"},
		{`[ \( ]; echo rc=$?`, "rc=0\n"},
		{`[ \) ]; echo rc=$?`, "rc=0\n"},
		{`test x; echo rc=$?`, "rc=0\n"},
		{`test ""; echo rc=$?`, "rc=1\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v", tc.command, err)
		}
		if got := out.String(); got != tc.want {
			t.Errorf("%q: stdout = %q, want %q (stderr %q)", tc.command, got, tc.want, errOut.String())
		}
		if errOut.Len() != 0 {
			t.Errorf("%q: stderr = %q, want none", tc.command, errOut.String())
		}
	}
}

// [ with no closing ] is dash's "[: missing ]" with status 2, also when the
// expression is otherwise malformed: the message names the builtin, not the
// statement position, and the status is the same for every arity. It used to
// say "[: missing matching ]" and succeed.
func TestTestMissingBracket(t *testing.T) {
	// dash prefixes it with $0 and the statement's line like any builtin error.
	for _, tc := range []struct{ command, wantErr string }{
		{`[ a; echo rc=$?`, "bssh: 1: [: missing ]\n"},
		{`[ a b; echo rc=$?`, "bssh: 1: [: missing ]\n"},
		{`[; echo rc=$?`, "bssh: 1: [: missing ]\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v", tc.command, err)
		}
		if got, want := out.String(), "rc=2\n"; got != want {
			t.Errorf("%q: stdout = %q, want %q", tc.command, got, want)
		}
		if got := errOut.String(); got != tc.wantErr {
			t.Errorf("%q: stderr = %q, want %q", tc.command, got, tc.wantErr)
		}
	}
}

// syncBuffer is a bytes.Buffer safe for a pipeline's concurrent writers,
// which os/exec feeds from a goroutine per command.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// The umask builtin reports the mask the shell was started with, and a mask
// it sets is inherited by the commands the shell starts, as under sh and
// bash: `umask 000; touch f` makes f 0666, not the shell's old 0644.
func TestUmaskInherited(t *testing.T) {
	old := syscall.Umask(0o027)
	defer syscall.Umask(old)
	t.Chdir(t.TempDir())
	var out, errOut syncBuffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In:      strings.NewReader(""),
		Command: "umask; umask 000; umask; touch f; : > g; ls -l f g | cut -c1-10",
		Out:     &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	want := "0027\n0000\n-rw-rw-rw-\n-rw-rw-rw-\n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q (stderr %q)", got, want, errOut.String())
	}
	// The process mask is the shell's mask afterwards: a later child of the
	// same process inherits it, as it would after a real shell.
	if got := syscall.Umask(0o027); got != 0 {
		t.Errorf("process umask after the shell = %04o, want 0000", got)
	}
}

// A umask set inside a subshell, a command substitution or a pipeline
// element stays there: the parent's mask and the process mask the next
// command inherits are unchanged, as under sh and bash. bssh used to panic
// on the first and leak the mask on the others. It also leaked from a
// pipeline's left element, which restores its mask only after the right one
// has exited: a slow left element put 077 back after the parent had
// restored 022, so the file below was 0600 in ~0.5% of runs.
func TestUmaskSubshellIsolated(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	t.Chdir(t.TempDir())
	var out, errOut syncBuffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""),
		Command: "umask 022; ( umask 077 ); echo sub=$(umask); " +
			"x=$(umask 077; umask); echo cmd=$x now=$(umask); " +
			"umask 077 | cat; echo pipe=$(umask); ( touch f ); ls -l f | cut -c1-10; " +
			"sleep 0.05 && umask 077 | cat; touch slow; ls -l slow | cut -c1-10",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	want := "sub=0022\ncmd=0077 now=0022\npipe=0022\n-rw-r--r--\n-rw-r--r--\n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q (stderr %q)", got, want, errOut.String())
	}
}

// A umask operand dash cannot read is dash's error, with its status 2:
// "Illegal number: N" for an operand that starts with a digit but is not
// octal, "Illegal mode: M" for anything else that is not a symbolic mode.
// bssh used to say `umask: N: invalid mode` with status 1, and refused an
// octal operand wider than four digits, where dash keeps the low nine
// bits: 77777 is 0777.
func TestUmaskOperandErrorsMatchDash(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, errOut, out string }{
		{"umask 8; echo st=$?", "bssh: 1: umask: Illegal number: 8\n", "st=2\n"},
		{"umask 999; echo st=$?", "bssh: 1: umask: Illegal number: 999\n", "st=2\n"},
		{"umask 0x10; echo st=$?", "bssh: 1: umask: Illegal number: 0x10\n", "st=2\n"},
		{"umask u+z; echo st=$?", "bssh: 1: umask: Illegal mode: u+z\n", "st=2\n"},
		{"umask u; echo st=$?", "bssh: 1: umask: Illegal mode: u\n", "st=2\n"},
		{"umask 77777; umask", "", "0777\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
			}
			if got := errOut.String(); got != tc.errOut {
				t.Errorf("stderr = %q, want %q", got, tc.errOut)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// A leading literal dot is what lets a wildcard match a leading dot, and the
// "." and ".." entries, as under sh: `.*` lists all three, while `*`, `?*` and
// `[.]*` still skip hidden names. bssh used to list neither "." nor ".." and
// let `[.]*` and `?hidden` match hidden files.
func TestDotGlob(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{".hidden", "visible"} {
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var out, errOut bytes.Buffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""),
		Command: `for p in .* .?* ..* * [.]* ?hidden .[x]* .*x; do ` +
			`printf '%s\n' "$p"; done`,
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	want := ".\n..\n.hidden\n" + // .*
		"..\n.hidden\n" + // .?*
		"..\n" + // ..*
		"visible\n" + // *
		"[.]*\n" + // [.]*
		"?hidden\n" + // ?hidden
		".[x]*\n" + // .[x]*
		".*x\n" // .*x
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q (stderr %q)", got, want, errOut.String())
	}
}

// ulimit shows and sets resource limits as dash does: -f is the file size in
// 512-byte blocks and the default resource, -H and -S pick the hard or soft
// limit, a set with neither changes both, -a lists every resource, and a bad
// number or option is status 2. A second operand is "too many arguments",
// also with -a, and a number too large for the limit wraps instead of
// failing, as dash's unchecked strtoull does. It used to be an unsupported
// builtin.
func TestUlimit(t *testing.T) {
	// Only soft limits are set: raising a hard one again needs privilege, and
	// this test runs in the test process. The corpus case compares the rest.
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
			t.Errorf("restoring the file size limit: %v", err)
		}
	})
	var out, errOut bytes.Buffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""), Command: "ulimit -S -f 100; echo f=$(ulimit -f); " +
			"ulimit -S -f 50; echo S=$(ulimit -S -f); " +
			"ulimit -n abc; echo bad=$?; ulimit -Z; echo opt=$?; " +
			"ulimit -a 5; echo many=$?; ulimit -f 1 2; echo two=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	want := "f=100\nS=50\nbad=2\nopt=2\nmany=2\ntwo=2\n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q (stderr %q)", got, want, errOut.String())
	}
	for _, msg := range []string{"bad number", "Illegal option -Z", "too many arguments"} {
		if !strings.Contains(errOut.String(), msg) {
			t.Errorf("stderr = %q, want %q", errOut.String(), msg)
		}
	}
}

// fg and bg without job control word dash's errors: a %spec is resolved
// first ("No such job: SPEC", or "No current job"/"No previous job" for the
// default specs with too few jobs), and a spec which does name a job is
// "job SPEC not created under job control" ("(null)" for no spec), status 2.
// A bare number, command word or pid never matches: dash reads %specs only.
// Measured with dash 0.5.12.
func TestFgBgMatchesDash(t *testing.T) {
	var out syncBuffer
	var errOut syncBuffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""), Command: "fg; echo 1=$?\n" +
			"fg %1; echo 2=$?\n" +
			"fg %-; echo 3=$?\n" +
			"fg nosuch; echo 4=$?\n" +
			"fg 12345; echo 5=$?\n" +
			"sleep 0.1 &\n" +
			"fg %1; echo 6=$?\n" +
			"bg %1; echo 7=$?\n" +
			"fg; echo 8=$?\n" +
			"fg %+; echo 9=$?\n" +
			"wait\n" +
			"fg; echo 10=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	want := "1=2\n2=2\n3=2\n4=2\n5=2\n6=2\n7=2\n8=2\n9=2\n10=2\n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q (stderr %q)", got, want, errOut.String())
	}
	// fg and bg share their exit status, so only the messages tell them apart.
	for _, msg := range []string{
		"fg: No current job",
		"fg: No such job: %1",
		"fg: No previous job",
		"fg: No such job: nosuch",
		"fg: No such job: 12345",
		"fg: job %1 not created under job control",
		"bg: job %1 not created under job control",
		"fg: job (null) not created under job control",
		"fg: job %+ not created under job control",
	} {
		if !strings.Contains(errOut.String(), msg) {
			t.Errorf("stderr = %q, want %q", errOut.String(), msg)
		}
	}
}

// unalias is dash's: options are read left to right until the first operand
// or --, -a clears every alias and ends the builtin (so -az clears but -za is
// an illegal -z, status 2), a missing name is "unalias: NAME not found" with
// status 1, and the names are removed one by one. Measured with dash 0.5.12.
func TestUnaliasMatchesDash(t *testing.T) {
	var out, errOut bytes.Buffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""), Command: "alias q=ls\n" +
			"unalias nosuch; echo 1=$?\n" +
			"unalias -z; echo 2=$?\n" +
			"unalias -za; echo 3=$?\n" +
			"alias q >/dev/null 2>&1; echo 4=$?\n" +
			"unalias q; echo 5=$?\n" +
			"alias q >/dev/null 2>&1; echo 6=$?\n" +
			"alias q=ls\nunalias -az; echo 7=$?\n" +
			"alias q >/dev/null 2>&1; echo 8=$?\n" +
			"alias q=ls\n" +
			"unalias -- -a; echo 9=$?\n" +
			"alias q >/dev/null 2>&1; echo 10=$?\n" +
			"unalias -a; echo 11=$?\n" +
			"alias q >/dev/null 2>&1; echo 12=$?\n" +
			"unalias -; echo 13=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	want := "1=1\n2=2\n3=2\n4=0\n5=0\n6=1\n7=0\n8=1\n9=1\n10=0\n11=0\n12=1\n13=1\n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q (stderr %q)", got, want, errOut.String())
	}
	for _, msg := range []string{
		"unalias: nosuch not found",
		"unalias: Illegal option -z",
		"unalias: -a not found",
		"unalias: - not found",
	} {
		if !strings.Contains(errOut.String(), msg) {
			t.Errorf("stderr = %q, want %q", errOut.String(), msg)
		}
	}
}

// An alias is rescanned while the command is read, as dash does: the first
// word it contributes is checked again, so a chain ends at its last alias, a
// loop stops at the alias already being read (it runs as a command, not
// found), a value ending in a blank makes the next word checked too, and an
// empty value leaves nothing. bssh used to expand one level only.
// Measured with dash 0.5.12.
func TestAliasRescanMatchesDash(t *testing.T) {
	var out, errOut bytes.Buffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""), Command: "alias a='echo A'\n" +
			"alias b=a\nb\n" +
			"alias c=b\nc\n" +
			"alias x=y\nalias y='echo Y'\nx\n" +
			"alias e=''\ne echo hi\n" +
			"alias f='echo F '\nalias g=echo\nf g hi\n" +
			"alias p='q r'\nalias q='echo Q'\np\n" +
			"alias l1=l2\nalias l2=l1\nl1 2>/dev/null; echo st=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	want := "A\nA\nY\nhi\nF echo hi\nQ r\nst=127\n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q (stderr %q)", got, want, errOut.String())
	}
}

// A printf error names the builtin and the argument or directive, as dash
// does: "printf: 12x: not completely converted", "printf: abc: expected
// numeric value", "printf: missing format character" when the format ends
// inside a directive (%5, %-, a lone %), and "printf: %\: invalid directive"
// for a backslash after the % (sh does not read it as an escape there). It
// used to leave out the "printf: " prefix and call a cut format an invalid
// directive. The bad argument still prints what it converted, and the status
// is sh's: 1 for an argument, 2 for the format.
func TestPrintfErrorMessages(t *testing.T) {
	var out, errOut bytes.Buffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""), Command: "printf '%d' 12x; echo rc=$?; " +
			"printf '%d' abc; echo rc=$?; printf '%5'; echo rc=$?; " +
			"printf '%\\n'; echo rc=$?; printf '%T'; echo rc=$?; " +
			"printf '%q' 1; echo rc=$?; printf; echo rc=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	want := "12rc=1\n0rc=1\nrc=2\nrc=2\nrc=2\nrc=2\nrc=2\n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q (stderr %q)", got, want, errOut.String())
	}
	for _, msg := range []string{
		"printf: 12x: not completely converted",
		"printf: abc: expected numeric value",
		"printf: %q: invalid directive",
		`printf: %\: invalid directive`,
		"printf: %T: invalid directive",
		"printf: usage: printf format [arg ...]",
	} {
		if !strings.Contains(errOut.String(), msg) {
			t.Errorf("stderr = %q, want %q", errOut.String(), msg)
		}
	}
}

// TestPrintfFloatUnderflowWarns: a nonzero float that is too small to be
// normal is "Numerical result out of range" on stderr and status 1, as C's
// strtod sets ERANGE, and the value still prints (1e-308 -> 0.000000).
// Go's ParseFloat reports no error for the subnormal range, so bssh used
// to print the value silently. A zero mantissa (0e999) and a value that is
// normal (1e-307) do not warn.
func TestPrintfFloatUnderflowWarns(t *testing.T) {
	var out, errOut bytes.Buffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""), Command: "printf '%f' 1e-308; echo rc=$?; " +
			"printf '%f' 1e-999; echo rc=$?; printf '%f' 0e999; echo rc=$?; " +
			"printf '%f' 1e-307; echo rc=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	want := "0.000000rc=1\n0.000000rc=1\n0.000000rc=0\n0.000000rc=0\n"
	if got := out.String(); got != want {
		t.Errorf("stdout = %q, want %q (stderr %q)", got, want, errOut.String())
	}
	if n := strings.Count(errOut.String(), "Numerical result out of range"); n != 2 {
		t.Errorf("stderr = %q, want two warnings", errOut.String())
	}
}

// TestTestAndOrLikeSh: [ evaluates -a and -o left to right with equal
// precedence, and ! negates one primary, as dash and bash --posix do. bssh
// used to give -a higher precedence and let ! extend over a following -a/-o
// expression, so [ ! a = b -o c = c ] was 1 where sh is 0.
func TestTestAndOrLikeSh(t *testing.T) {
	for _, tc := range []struct{ command, want string }{
		{`[ ! a = b -o c = c ]; echo rc=$?`, "rc=0\n"},
		{`[ ! a = a -o c = d ]; echo rc=$?`, "rc=1\n"},
		{`[ ! a = b -a c = c ]; echo rc=$?`, "rc=0\n"},
		{`[ ! a = a -a c = c ]; echo rc=$?`, "rc=1\n"},
		{`[ ! ! a = b ]; echo rc=$?`, "rc=1\n"},
		{`[ x -o y -a "" ]; echo rc=$?`, "rc=0\n"},
		{`[ "" -a x -o y ]; echo rc=$?`, "rc=0\n"},
		{`[ ! a = b -o c = c -a 0 = 1 ]; echo rc=$?`, "rc=0\n"},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v, want nil", tc.command, err)
		}
		if got := out.String(); got != tc.want {
			t.Errorf("%q: stdout = %q, want %q (stderr %q)", tc.command, got, tc.want, errOut.String())
		}
	}
}

// TestTestLikeDash: the three-word corners of [ where dash is not a
// precedence grammar (its src/bltin/test.c), so a parser that looks like one
// diverges: a middle binary operator compares the outer words as plain
// operands ([ ! = x ] is "!" = "x", 1), a word after -a is an operand even
// when it is -a ([ -a -a x ] is 0), a unary -a is not a test but "[: -a:
// unexpected operator" ([ -a x ], 2), and a leading ! is not toggled but
// makes the whole result its negation ([ ! ! a = b ] is 1 for b, not 0).
func TestTestLikeDash(t *testing.T) {
	for _, tc := range []struct{ command, want, wantErr string }{
		{`[ ! = x ]; echo rc=$?`, "rc=1\n", ""},
		{`[ -n = x ]; echo rc=$?`, "rc=1\n", ""},
		{`[ -a -a x ]; echo rc=$?`, "rc=0\n", ""},
		{`[ -o -a x ]; echo rc=$?`, "rc=0\n", ""},
		{`[ -a x ]; echo rc=$?`, "rc=2\n", "[: -a: unexpected operator"},
		{`[ ! -a x ]; echo rc=$?`, "rc=2\n", "[: -a: unexpected operator"},
		{`[ ! ! a = b ]; echo rc=$?`, "rc=1\n", ""},
		{`[ ! ! a = a ]; echo rc=$?`, "rc=0\n", ""},
		// No expression is false: dash's res starts at 1, and a leading
		// "!" clears it. [ ] and bare test used to be true.
		{`[ ]; echo rc=$?`, "rc=1\n", ""},
		{`test; echo rc=$?`, "rc=1\n", ""},
		{`[ ! ! ]; echo rc=$?`, "rc=1\n", ""},
	} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: tc.command,
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("%q: shell = %v, want nil", tc.command, err)
		}
		if got := out.String(); got != tc.want {
			t.Errorf("%q: stdout = %q, want %q (stderr %q)", tc.command, got, tc.want, errOut.String())
		}
		if !strings.Contains(errOut.String(), tc.wantErr) {
			t.Errorf("%q: stderr = %q, want %q", tc.command, errOut.String(), tc.wantErr)
		}
	}
}

// A here-document on a descriptor above 2 stays on that descriptor, as dash
// and bash do with `exec 4<<E` then `read <&4`; bssh used to make it stdin, so
// the descriptor was never opened. Reading an unopened descriptor says dash's
// "Bad file descriptor" with status 2, not "unhandled <& arg".
func TestHeredocOnFdAndBadFd(t *testing.T) {
	var out, errOut bytes.Buffer
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""),
		Command: "exec 4<<E\nline four\nE\nread l <&4\necho \"l=$l\"\n" +
			"cat <&9\necho st=$?",
		Out: &out, Err: &errOut, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
	}
	if got, want := out.String(), "l=line four\nst=2\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if !strings.Contains(errOut.String(), "9: Bad file descriptor") {
		t.Errorf("stderr = %q, want dash's bad file descriptor line", errOut.String())
	}
}

// A here-document cut short by EOF keeps exactly the bytes it read, as dash
// writes them: no newline is added to a body whose last line has none. bssh
// appended one ("Like Bash"), so `cat <<EOF` then `hi` printed "hi\n".
func TestHeredocAtEOFKeepsItsBytes(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, out string }{
		{"cat <<EOF\nhi", "hi"},
		{"cat <<EOF\nhi\nthere", "hi\nthere"},
		{"echo x\ncat <<EOF\nhi", "x\nhi"},
		{"cat <<EOF\nhi\nEOF\n", "hi\n"},
		{"cat <<-EOF\n\thi", "hi"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// `exec 4>&2` and `exec 3>&1` duplicate the shell's standard streams onto a
// descriptor, and a write through it lands where they point, as dash does.
// The session's output is a writer, not a file, so bssh said `unhandled >&
// arg: "2"` and the descriptor stayed closed. The copy is a real descriptor
// of the process: on a file stream it writes to the same file, and on a
// writer (the CLI's stderr is a MultiWriter) it is accepted, going to the
// process's own descriptor as /dev/stdout and /dev/stderr name it.
func TestExecDuplicatesStandardStreams(t *testing.T) {
	file := filepath.Join(t.TempDir(), "out")
	f, err := os.Create(file)
	if err != nil {
		t.Fatal(err)
	}
	s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
		In: strings.NewReader(""), Command: "exec 3>&1\necho to-3 >&3\n",
		Out: f, Err: io.Discard, Log: io.Discard,
	}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("shell = %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if kept, err := os.ReadFile(file); err != nil || string(kept) != "to-3\n" {
		t.Errorf("the file 3 wrote to = %q, %v; want %q", kept, err, "to-3\n")
	}

	for _, stream := range []string{"1", "2"} {
		var out, errOut bytes.Buffer
		s := &session{net: &netfile.Network{Name: "home"}, opts: Options{
			In: strings.NewReader(""), Command: "exec 3>&" + stream + "\necho st=$?\n",
			Out: &out, Err: &errOut, Log: io.Discard,
		}}
		if err := s.shell(context.Background()); err != nil {
			t.Fatalf("exec 3>&%s: shell = %v", stream, err)
		}
		if got, want := out.String(), "st=0\n"; got != want {
			t.Errorf("exec 3>&%s: stdout = %q, want %q", stream, got, want)
		}
		if got := errOut.String(); got != "" {
			t.Errorf("exec 3>&%s: stderr = %q, want none", stream, got)
		}
	}
}

// pwd, cd and umask take only the options dash has, and a bad one is dash's
// "Illegal option -X" with status 2, not fatal. pwd ignores operands, cd
// takes the first operand only and says "can't cd to PATH" on failure, an
// empty cd operand is a no-op, and umask -S prints without a prefix. bssh
// used to reject `pwd --` and `cd -L`, print `invalid option: "-x"`, and
// take bash's `umask -p`.
func TestPwdCdUmaskOptionsMatchDash(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, errOut, out string }{
		{"pwd -x; echo st=$?", "bssh: 1: pwd: Illegal option -x\n", "st=2\n"},
		{"pwd -L -- >/dev/null; echo st=$?", "", "st=0\n"},
		{"pwd -LP >/dev/null; echo st=$?", "", "st=0\n"},
		{"cd -x /; echo st=$?", "bssh: 1: cd: Illegal option -x\n", "st=2\n"},
		{"cd -- /; echo st=$?", "", "st=0\n"},
		{"cd -L /; echo st=$?", "", "st=0\n"},
		// A bare missing name under / is bssh's machine hint now, not
		// dash's "can't cd": it names what to try (novice T11).
		{"cd /nosuchdir; echo st=$?", "cd: /nosuchdir: No such file or directory (nosuchdir is not a machine of home: it has alpha; bssh show home lists them)\n", "st=2\n"},
		{"cd ''; echo st=$?", "", "st=0\n"},
		{"umask -9; echo st=$?", "bssh: 1: umask: Illegal option -9\n", "st=2\n"},
		{"umask -p; echo st=$?", "bssh: 1: umask: Illegal option -p\n", "st=2\n"},
		{"umask -S", "", "u=rwx,g=rx,o=rx\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
			}
			if got := errOut.String(); got != tc.errOut {
				t.Errorf("stderr = %q, want %q", got, tc.errOut)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// cd searches CDPATH for a plain relative name, as dash does: the first
// existing directory among the non-empty entries wins (even over the current
// directory) and is printed unless the entry is "." or the current directory.
// The search does not apply to names starting with "." or "/" or containing
// "/". `cd -` with OLDPWD unset or empty goes to the current directory with
// status 0 instead of failing, and a set but bad OLDPWD still fails. bssh
// used to ignore CDPATH and fail `cd -` without OLDPWD.
func TestCdPathAndDashMatchDash(t *testing.T) {
	base := t.TempDir()
	for _, dir := range []string{"cd/y", "cd/.hidden", "y", ".hidden"} {
		if err := os.MkdirAll(filepath.Join(base, dir), 0o750); err != nil {
			t.Fatal(err)
		}
	}
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, errOut, out string }{
		{"CDPATH=cd; cd y >/dev/null; echo st=$? pwd=$(pwd)", "", "st=0 pwd=" + base + "/cd/y\n"},
		{"CDPATH=cd; cd y; echo st=$?", "", base + "/cd/y\nst=0\n"},
		{"CDPATH=:cd; cd y >/dev/null; echo st=$? pwd=$(pwd)", "", "st=0 pwd=" + base + "/y\n"},
		{"CDPATH=cd; cd .hidden; echo st=$?", "", base + "/cd/.hidden\nst=0\n"},
		{"CDPATH=cd; cd ./y >/dev/null; echo st=$? pwd=$(pwd)", "", "st=0 pwd=" + base + "/y\n"},
		{"CDPATH=cd; cd nope; echo st=$?", "bssh: 2: cd: can't cd to nope\n", "st=2\n"},
		{"unset OLDPWD; cd - >/dev/null; echo st=$?", "", "st=0\n"},
		{"OLDPWD=; cd - >/dev/null; echo st=$?", "", "st=0\n"},
		// OLDPWD is a bare missing name under / too, so it gets the machine
		// hint; the printed OLDPWD is unchanged.
		{"OLDPWD=/nosuchdir; cd -; echo st=$?", "cd: /nosuchdir: No such file or directory (nosuchdir is not a machine of home: it has alpha; bssh show home lists them)\n", "/nosuchdir\nst=2\n"},
		// A non-OS failure of the path itself (ENOTDIR, a symlink loop) is
		// dash's "can't cd to PATH" too: dash words every failed chdir
		// itself and never shows "not a directory".
		{": > file; cd file/x; echo st=$?", "bssh: 2: cd: can't cd to file/x\n", "st=2\n"},
		{"ln -s loop loop; cd loop; echo st=$?", "bssh: 2: cd: can't cd to loop\n", "st=2\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: "cd " + base + "\n" + tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
			}
			if got := errOut.String(); got != tc.errOut {
				t.Errorf("stderr = %q, want %q", got, tc.errOut)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}

// declare's bad option is bash's error: status 2, the builtin's name, and not
// fatal, so the rest of the script runs (also inside a function, where it is
// local). It used to exit 0.
func TestDeclareBadOption(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	for _, tc := range []struct{ command, errOut, out string }{
		{"declare -Z; echo st=$?", "bssh: 1: declare: invalid option \"-Z\"\n", "st=2\n"},
		{"f() { declare -Z; echo in=$?; }; f; echo st=$?", "bssh: 1: declare: invalid option \"-Z\"\n", "in=2\nst=0\n"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var out, errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			}}
			if err := s.shell(context.Background()); err != nil {
				t.Fatalf("shell = %v (stderr %q)", err, errOut.String())
			}
			if got := errOut.String(); got != tc.errOut {
				t.Errorf("stderr = %q, want %q", got, tc.errOut)
			}
			if got := out.String(); got != tc.out {
				t.Errorf("stdout = %q, want %q", got, tc.out)
			}
		})
	}
}
