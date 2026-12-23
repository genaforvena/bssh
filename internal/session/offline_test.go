package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/genaforvena/bssh/internal/netfile"
)

// TestOfflineMemberPrintsNothing: placing a path under an offline member only
// reports it. The failure is printed by the one place that knows the command
// (the exec hint, the lazy mount, or the start of an interactive shell), so a
// path touched by several handlers is not named several times.
func TestOfflineMemberPrintsNothing(t *testing.T) {
	var errOut bytes.Buffer
	s := &session{
		net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
			{Name: "alpha"}, {Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH},
		}},
		opts:    Options{Err: &errOut},
		offline: map[string]bool{"beta": true},
	}
	if off := s.offlineMember("/nosuch/etc/hostname"); off != nil {
		t.Fatalf("a path outside every member is offline: %v", off)
	}
	for _, p := range []string{"/beta/etc/hostname", "/beta/other"} {
		if off := s.offlineMember(p); off == nil || off.Error() != "beta is offline" {
			t.Fatalf("offlineMember(%q) = %v, want beta is offline", p, off)
		}
	}
	if errOut.Len() != 0 {
		t.Fatalf("offlineMember printed %q, want nothing", errOut.String())
	}
}

// TestNameOfflineAtSessionStart: a bare shell (no command, no script) names
// every offline member once, at the start, in network order; a later touch
// does not repeat it. Rows 4.5 and 9.1: an interactive session is never
// silent about a member it left out.
func TestNameOfflineAtSessionStart(t *testing.T) {
	var errOut bytes.Buffer
	s := &session{
		net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
			{Name: "alpha"},
			{Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH},
			{Name: "gamma", Host: "192.0.2.2", Kind: netfile.SSH},
		}},
		opts:    Options{Err: &errOut},
		offline: map[string]bool{"gamma": true, "beta": true},
	}
	s.nameOffline()
	if got, want := errOut.String(), "bssh: beta is offline\nbssh: gamma is offline\n"; got != want {
		t.Fatalf("start of the shell printed %q, want %q", got, want)
	}
	s.nameOffline()
	_ = s.offlineMember("/beta/etc/hostname")
	if strings.Count(errOut.String(), "is offline") != 2 {
		t.Fatalf("a member was named more than once: %q", errOut.String())
	}
}

// TestOfflineRunNamesMemberOnce: a COMMAND that reads a path under an offline
// member fails at once, and its stderr names the member exactly once -- in
// the line naming the command -- with no bare "bssh: <member> is offline"
// notice in front (the owner's row: "cat /beta/Users" printed both).
func TestOfflineRunNamesMemberOnce(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"}, {Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH},
	}}
	for _, command := range []string{"cat /beta/etc/hostname", "cat < /beta/etc/hostname", "ls /beta", "head -2 /beta/etc/hostname", "sha256sum /beta/etc/hostname", "tee /beta/tmp/x", "date -u | tee /beta/tmp/x"} {
		t.Run(command, func(t *testing.T) {
			var errOut syncBuffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: command,
				Out: io.Discard, Err: &errOut, Log: io.Discard,
			}, offline: map[string]bool{"beta": true}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() == 0 {
				t.Fatalf("Run = %v, want a non-zero exit status", err)
			}
			if got := strings.Count(errOut.String(), "beta is offline"); got != 1 {
				t.Fatalf("stderr names the member %d times, want once: %q", got, errOut.String())
			}
			if strings.Contains(errOut.String(), "bssh: beta is offline\n") {
				t.Fatalf("stderr has a bare offline notice beside the command's: %q", errOut.String())
			}
		})
	}
	// A program named by a path under the member is the owner's own row
	// (`bssh home /beta/sha256sum FILE`): the line names the member, once,
	// from the exec hint -- the program word is never looked up, so nothing
	// else speaks.
	t.Run("/beta/bin/tool", func(t *testing.T) {
		var errOut bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: "/beta/bin/tool --version",
			Out: io.Discard, Err: &errOut, Log: io.Discard,
		}, offline: map[string]bool{"beta": true}}
		var status ExitStatus
		if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() == 0 {
			t.Fatalf("Run = %v, want a non-zero exit status", err)
		}
		if want := "bssh: /beta/bin/tool: beta is offline\n"; errOut.String() != want {
			t.Fatalf("stderr = %q, want %q", errOut.String(), want)
		}
	})
	// cd goes through the stat and access handlers, not a program's own
	// open: it says the member is offline too, not dash's "can't cd".
	for _, tc := range []struct{ command, path string }{
		{"cd /beta", "/beta"},
		{"cd /beta/etc", "/beta/etc"},
		{"cd /beta && pwd", "/beta"},
	} {
		t.Run(tc.command, func(t *testing.T) {
			var errOut bytes.Buffer
			s := &session{net: n, opts: Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: io.Discard, Err: &errOut, Log: io.Discard,
			}, offline: map[string]bool{"beta": true}}
			var status ExitStatus
			if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() == 0 {
				t.Fatalf("Run = %v, want a non-zero exit status", err)
			}
			// The path is quoted and the state explained: `cd /beta` said
			// only `beta is offline`, which a reader cannot tell from a
			// member that is merely un-joined, and join would not help
			// (DM #1333).
			if want := "bssh: 1: cd: " + tc.path + ": beta is offline (it does not answer now, so join cannot help yet; bssh show home lists its state)\n"; errOut.String() != want {
				t.Fatalf("stderr = %q, want %q", errOut.String(), want)
			}
		})
	}

	// A redirect into an offline member is the same open: it says the member
	// is offline, once, and fails the statement with status 2 as dash does
	// for any failed open -- the rest of the line still runs, as it does
	// locally (#952). The shell here prints nothing for the echo: its output
	// goes to Out, which this test discards, and only stderr is kept.
	var errOut bytes.Buffer
	s := &session{net: n, opts: Options{
		In: strings.NewReader(""), Command: "echo x > /beta/tmp/x; echo rc=$?",
		Out: io.Discard, Err: &errOut, Log: io.Discard,
	}, offline: map[string]bool{"beta": true}}
	if err := s.shell(context.Background()); err != nil {
		t.Fatalf("Run = %v, want the echo's success", err)
	}
	want := "bssh: 1: cannot create /beta/tmp/x: beta is offline\n"
	if errOut.String() != want {
		t.Fatalf("stderr = %q, want %q", errOut.String(), want)
	}
	// touch is a program, not a redirect: the exec hint names the member
	// once, in its own line, and the command exits 1. A fresh session and
	// reader: reusing the first run's would race its stdin copy.
	errOut.Reset()
	s = &session{net: n, opts: Options{
		In: strings.NewReader(""), Command: "touch /beta/x",
		Out: io.Discard, Err: &errOut, Log: io.Discard,
	}, offline: map[string]bool{"beta": true}}
	var status ExitStatus
	if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() != 1 {
		t.Fatalf("touch Run = %v, want exit status 1", err)
	}
	if want := "bssh: touch: beta is offline\n"; errOut.String() != want {
		t.Fatalf("touch stderr = %q, want %q", errOut.String(), want)
	}
}

// TestApplySkip: BSSH_SKIP leaves members out as if offline, and an unknown
// name is reported once instead of being dropped silently (row 10.4). A
// skipped member is not named at start (#434): like a real offline member it
// is named only when touched, or at the start of a bare shell (nameOffline).
func TestApplySkip(t *testing.T) {
	var errOut bytes.Buffer
	s := &session{
		net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
			{Name: "alpha"},
			{Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH},
			{Name: "router", Host: "192.0.2.2", Kind: netfile.Light},
		}},
		opts:    Options{Err: &errOut, Skip: "router,beta,gamma"},
		offline: map[string]bool{},
		said:    map[string]bool{},
	}
	s.applySkip()
	if !s.offline["beta"] || !s.offline["router"] || s.offline["alpha"] {
		t.Fatalf("offline = %v, want beta and router", s.offline)
	}
	if got, want := errOut.String(), "bssh: BSSH_SKIP names gamma, which is not a machine of home: it is skipped; bssh show home lists them, and unset BSSH_SKIP (env -u BSSH_SKIP) to stop skipping\n"; got != want {
		t.Fatalf("applySkip printed %q, want only %q: skipped members are named when touched, not here (#434)", got, want)
	}
	// Run applies the list a second time after the start probe; the unknown
	// name must not be reported again (#845: one command printed it twice).
	s.applySkip()
	if got, want := errOut.String(), "bssh: BSSH_SKIP names gamma, which is not a machine of home: it is skipped; bssh show home lists them, and unset BSSH_SKIP (env -u BSSH_SKIP) to stop skipping\n"; got != want {
		t.Fatalf("a second applySkip printed %q, want %q once per run", got, want)
	}
	s.nameOffline()
	want := "bssh: BSSH_SKIP names gamma, which is not a machine of home: it is skipped; bssh show home lists them, and unset BSSH_SKIP (env -u BSSH_SKIP) to stop skipping\nbssh: beta is offline\nbssh: router is offline\n"
	if errOut.String() != want {
		t.Fatalf("bare shell start printed %q, want %q", errOut.String(), want)
	}
}

// TestOfflineLightRunNamesMemberOnce: a COMMAND touching a sleeping light
// member names it exactly once, in the failing line, with no bare notice in
// front (#434: `cat /router/etc/hostname` printed "router is offline" twice).
func TestOfflineLightRunNamesMemberOnce(t *testing.T) {
	point := filepath.Join(t.TempDir(), "beta")
	beta := &lazyMember{m: netfile.Machine{Name: "beta", Host: "192.0.2.1", Kind: netfile.Light}, point: point}
	beta.reachOnce.Do(func() { beta.reach = offline })
	var errOut bytes.Buffer
	s := &session{
		net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
			{Name: "alpha"}, {Name: "beta", Host: "192.0.2.1", Kind: netfile.Light},
		}},
		opts: Options{
			In: strings.NewReader(""), Command: "cat " + point + "/etc/hostname",
			Out: io.Discard, Err: &errOut, Log: io.Discard,
		},
		offline: map[string]bool{},
		lazy:    map[string]*lazyMember{"beta": beta},
	}
	var status ExitStatus
	if err := s.shell(context.Background()); !errors.As(err, &status) || status.ExitCode() == 0 {
		t.Fatalf("Run = %v, want a non-zero exit status", err)
	}
	if got := strings.Count(errOut.String(), "beta is offline"); got != 1 {
		t.Fatalf("stderr names the member %d times, want once: %q", got, errOut.String())
	}
	if !strings.Contains(errOut.String(), "bssh: cat: beta is offline\n") {
		t.Fatalf("stderr lacks the command's failing line: %q", errOut.String())
	}
}

// TestSkippedRunIsSilentUntilTouched: with BSSH_SKIP set, a command that
// never mentions the skipped member is not told about it (#434: `echo hi`
// printed "router is offline" although router was skipped, not checked).
func TestSkippedRunIsSilentUntilTouched(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"}, {Name: "beta", Host: "192.0.2.1", Kind: netfile.SSH},
	}}
	for _, tc := range []struct {
		command string
		offline int
	}{
		{"echo hi", 0},
		{"cat /beta/etc/hostname", 1},
	} {
		var errOut bytes.Buffer
		s := &session{net: n, opts: Options{
			In: strings.NewReader(""), Command: tc.command, Skip: "beta",
			Out: io.Discard, Err: &errOut, Log: io.Discard,
		}, offline: map[string]bool{}}
		s.applySkip()
		var status ExitStatus
		err := s.shell(context.Background())
		if tc.offline == 0 && err != nil {
			t.Fatalf("%q: Run = %v, want success", tc.command, err)
		}
		if tc.offline == 1 && (!errors.As(err, &status) || status.ExitCode() == 0) {
			t.Fatalf("%q: Run = %v, want a non-zero exit status", tc.command, err)
		}
		if got := strings.Count(errOut.String(), "beta is offline"); got != tc.offline {
			t.Fatalf("%q: stderr names the member %d times, want %d: %q", tc.command, got, tc.offline, errOut.String())
		}
	}
}

// TestReachStatesSkipsLightMembers: a light member is not dialed at session
// start (row 10.8: an untouched member costs nothing, not even a dial). It is
// dialed when first touched, and then a member that does not answer is left out
// like any other (row 10.10), so it is never mounted while asleep. A phone over
// adb is not dialed with ssh, and the local machine never is.
func TestReachStatesSkipsLightMembers(t *testing.T) {
	// A port nothing listens on: ssh is refused at once, the same answer as
	// an unreachable machine, and the test does not wait for a timeout.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	dead := "127.0.0.1:" + strconv.Itoa(port)
	s := &session{net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"},
		{Name: "router", Host: dead, Kind: netfile.Light},
		{Name: "phone", Host: "adb:SERIAL", Kind: netfile.Light, ADB: "SERIAL"},
	}}}
	start := time.Now()
	states := s.reachStates()
	if _, ok := states["alpha"]; ok {
		t.Fatalf("the local machine was dialed: %v", states)
	}
	if _, ok := states["phone"]; ok {
		t.Fatalf("the adb phone was dialed with ssh: %v", states)
	}
	if _, ok := states["router"]; ok {
		t.Fatalf("the light router was dialed at session start: %v", states)
	}
	if elapsed := time.Since(start); elapsed > reachWait+2*time.Second {
		t.Fatalf("the dials took %s", elapsed)
	}
	if r := (&lazyMember{m: netfile.Machine{Name: "router", Host: dead}}).reachState(); r != offline {
		t.Fatalf("router at a closed port = %v, want offline on first touch", r)
	}
}

// TestReachStatesProbeIsShort: the dial at session start is a probe, bounded by
// probeWait, not by the longer reachWait a real touch gets. The owner saw a
// `bssh NAME true` cost 4 s while one member was unreachable (#375): a start must
// not pay the touch wait for a member it only checks.
//
// The exact option is asserted, because ssh's ConnectTimeout is what actually
// cuts the wait: a context alone does not make ssh stop at the banner exchange.
func TestReachStatesProbeIsShort(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	stub := "#!/bin/sh\nfor a; do case $a in -o) ;; ConnectTimeout=*) echo \"$a\" >> " + log + ";; esac; done\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	s := &session{net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"},
		{Name: "beta", Host: "user@beta", Kind: netfile.SSH},
	}}}
	start := time.Now()
	states := s.reachStates()
	elapsed := time.Since(start)
	if states["beta"] != offline {
		t.Fatalf("a silent member = %v, want offline", states["beta"])
	}
	if elapsed >= reachWait {
		t.Fatalf("the start probe took %s, want under reachWait (%s): it waited like a real touch", elapsed, reachWait)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("the start probe ran no ssh: %v", err)
	}
	if got, want := strings.TrimSpace(string(b)), "ConnectTimeout="+strconv.Itoa(int(probeWait/time.Second)); got != want {
		t.Fatalf("the start probe asked ssh %q, want %q", got, want)
	}
}

// TestReachStatesDoesNotDialSkipped: a member BSSH_SKIP left out is not
// dialed, so it costs nothing -- not even the probe wait. The owner saw
// `BSSH_SKIP=beta,router bssh home ...` still take a second (#834): the probe
// ran before the skip was applied.
func TestReachStatesDoesNotDialSkipped(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	stub := "#!/bin/sh\necho \"$*\" >> " + log + "\nexec sleep 30\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	s := &session{
		net: &netfile.Network{Name: "home", Machines: []netfile.Machine{
			{Name: "alpha"},
			{Name: "beta", Host: "user@beta", Kind: netfile.SSH},
		}},
		opts:    Options{Err: io.Discard, Skip: "beta"},
		offline: map[string]bool{},
	}
	s.applySkip()
	start := time.Now()
	states := s.reachStates()
	if elapsed := time.Since(start); elapsed >= probeWait {
		t.Fatalf("a start with beta skipped waited %s: it dialed the skipped member", elapsed)
	}
	if _, ok := states["beta"]; ok {
		t.Fatalf("the skipped member was dialed: %v", states)
	}
	if b, err := os.ReadFile(log); err == nil {
		t.Fatalf("ssh ran for a skipped member: %q", b)
	}
}

// TestDevNullIsNotATerminal: /dev/null is a character device, but not a
// terminal. Taking it for one made `bssh NAME </dev/null` enter the
// interactive path and fail with "inappropriate ioctl for device" instead of
// running the input as a script.
func TestDevNullIsNotATerminal(t *testing.T) {
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if isTerminal(f) {
		t.Fatal("/dev/null was taken for a terminal")
	}
	if isTerminalWriter(f) {
		t.Fatal("/dev/null was taken for a terminal on output")
	}
	if restore, err := rawMode(f); err != nil {
		t.Fatalf("rawMode on /dev/null: %v", err)
	} else {
		restore()
	}
}

// TestRunKeepsCommandStatus: a command that ends non-zero is the run's own
// status, so bssh exits with it and prints no error line of its own. The
// owner's usage log has interactive `bssh home` runs ending 129 (128+SIGHUP,
// the window closing or a hangup) with an empty err: that is the session
// ending, not a bssh failure. A command canceled from outside (a SIGTERM on
// bssh) must not print its internal reason either -- "bssh: context canceled"
// names a Go detail, and the exit status already says the signal.
func TestRunKeepsCommandStatus(t *testing.T) {
	for _, tc := range []struct {
		name    string
		command string
		cancel  bool
		want    int // the run's exit code
	}{
		{name: "a command killed by HUP", command: "sh -c 'kill -HUP $$'", want: 129},
		{name: "a command ended by a signal", command: "sh -c 'kill -TERM $$'", want: 143},
		{name: "a canceled run", command: "sleep 5", cancel: true, want: 130},
	} {
		t.Run(tc.name, func(t *testing.T) {
			n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancel {
				go func() { time.Sleep(200 * time.Millisecond); cancel() }()
			}
			errOut := &strings.Builder{}
			err := Run(ctx, n, Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: io.Discard, Err: errOut, Log: io.Discard,
			})
			if tc.cancel {
				if err != nil {
					t.Fatalf("a canceled run returned %v, want nil", err)
				}
				if strings.Contains(errOut.String(), "context canceled") {
					t.Fatalf("a canceled run printed %q: the internal reason is not the user's error", errOut.String())
				}
				return
			}
			var status ExitStatus
			if !errors.As(err, &status) || status.ExitCode() != tc.want {
				t.Fatalf("Run = %v (%T), want exit status %d", err, err, tc.want)
			}
			if errOut.String() != "" {
				t.Fatalf("a command's own status printed %q, want no bssh error line", errOut.String())
			}
		})
	}
}
