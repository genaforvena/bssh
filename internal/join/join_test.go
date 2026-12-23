package join

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/genaforvena/bssh/internal/netfile"
)

func TestStateScript(t *testing.T) {
	root := t.TempDir()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Symlink("/", filepath.Join(root, "alpha")))
	must(os.Mkdir(filepath.Join(root, "beta"), 0o700))
	must(os.Mkdir(filepath.Join(root, "gamma"), 0o700))
	must(os.WriteFile(filepath.Join(root, "gamma", "x"), nil, 0o600))
	must(os.Symlink("/nowhere", filepath.Join(root, "delta")))
	cmd := exec.Command("sh")
	cmd.Stdin = strings.NewReader(stateScript(root, "alpha", []string{"alpha", "beta", "gamma", "delta", "epsilon"}))
	out, err := cmd.Output()
	must(err)
	if got, want := strings.Join(strings.Fields(string(out)), " "), "done done taken taken free"; got != want {
		t.Fatalf("states = %q; want %q", got, want)
	}
}

// TestJoinLoginHint: a member that refuses the key is told what to type (row
// 9.3: a member needing a password for join says to run bssh join NAME), not
// just the raw ssh error.
func TestJoinLoginHint(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\necho 'Permission denied (publickey,password).' >&2\nexit 255\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "beta", Host: "user@host", Kind: netfile.SSH}}}
	err := Join(context.Background(), n, Options{})
	if err == nil || !strings.Contains(err.Error(), "run bssh join home from a terminal") {
		t.Fatalf("Join with a refused key = %v", err)
	}
}

// TestJoinTimeoutNoHint: an unreachable member (ssh timed out, no refusal of
// the key) must not be told to join: the join cannot help a dead connection.
func TestJoinTimeoutNoHint(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\necho 'Connection timed out during banner exchange' >&2\nexit 255\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "beta", Host: "user@host", Kind: netfile.SSH}}}
	err := Join(context.Background(), n, Options{})
	if err == nil || strings.Contains(err.Error(), "bssh join home") {
		t.Fatalf("Join with an unreachable member = %v", err)
	}
}

// TestSSHRunnerBounded checks what row 4.5 needs of the preflight's ssh: a
// connect timeout and BatchMode, so an offline member fails in bounded time
// instead of hanging on the 75 s TCP default or asking for a password with no
// terminal. A stub ssh on PATH records its arguments.
func TestSSHRunnerBounded(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$*\" > " + log + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	_, _ = SSHRunner(netfile.Machine{Name: "beta", Host: "user@host", Kind: netfile.SSH})(context.Background(), "in", "sh", "-c", "true")
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ConnectTimeout=10", "BatchMode=yes", "user@host", "sh -c true"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("ssh args %q do not contain %q", got, want)
		}
	}
}

// TestJoinLeavesOutUnreachable: a member that cannot be reached is named and
// left out, the others are still joined, and the join fails so a second run
// finishes the rest (row 9.5). The stub ssh answers "done done" for the
// reachable member (so nothing is created on this test's own filesystem) and
// times out for the other.
func TestJoinLeavesOutUnreachable(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\n" +
		"case \"$*\" in\n" +
		"*unreachable*) echo 'Connection timed out during banner exchange' >&2; exit 255;;\n" +
		"esac\n" +
		"echo done done\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: "user@reachable", Kind: netfile.SSH},
		{Name: "gamma", Host: "user@unreachable", Kind: netfile.SSH},
	}}
	var log strings.Builder
	err := Join(context.Background(), n, Options{Log: &log})
	if err == nil || !strings.Contains(err.Error(), "gamma") {
		t.Fatalf("Join = %v, want an error naming gamma", err)
	}
	if !strings.Contains(log.String(), "alpha: already joined") {
		t.Fatalf("log = %q: alpha was not joined", log.String())
	}
	if strings.Contains(log.String(), "gamma: already joined") {
		t.Fatalf("log = %q: gamma was called already joined", log.String())
	}
}

// TestJoinSkipsLight: a light member is never joined, so join creates nothing
// on it and says so in one line (row 10.1). The stub ssh records every command
// it is given, so a check or create on the light member's behalf would show.
func TestJoinSkipsLight(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + log + "\necho done done\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: "user@reachable", Kind: netfile.SSH},
		{Name: "router", Host: "192.0.2.1", Kind: netfile.Light},
	}}
	var out strings.Builder
	if err := Join(context.Background(), n, Options{Log: &out}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "router: light member, nothing to join") {
		t.Errorf("log = %q: the light member is not said to be skipped", out.String())
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "192.0.2.1") {
		t.Errorf("ssh was run for the light member: %s", data)
	}
}

// TestJoinSkipsBSSHSkip: BSSH_SKIP leaves a member out of join: nothing is
// checked or created on it, one line says so, and an unknown name is
// reported. Row 10.4.
func TestJoinSkipsBSSHSkip(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + log + "\necho done done\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: "user@reachable", Kind: netfile.SSH},
		{Name: "beta", Host: "user@skipped", Kind: netfile.SSH},
	}}
	var out strings.Builder
	if err := Join(context.Background(), n, Options{Log: &out, Skip: "beta,gamma"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "beta: left out (BSSH_SKIP)") {
		t.Errorf("log = %q: the skipped member is not named", out.String())
	}
	if !strings.Contains(out.String(), "BSSH_SKIP names gamma, which is not a machine of home") {
		t.Errorf("log = %q: the unknown name is not reported", out.String())
	}
	if !strings.Contains(out.String(), "alpha: already joined") {
		t.Errorf("log = %q: alpha was not joined", out.String())
	}
	if strings.Contains(out.String(), "beta: already joined") {
		t.Errorf("log = %q: the skipped member was still handled", out.String())
	}
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "skipped") {
		t.Errorf("ssh was run for the skipped member: %s", data)
	}
}

// TestCheckMounts: a /<name> left mounted on this machine (a session that
// crashed or lost its peer) is named with how to clear it, instead of every
// later path under it hanging. A name of the network that is not mounted, and
// a machine with no mount table at all, pass.
func TestCheckMounts(t *testing.T) {
	table := filepath.Join(t.TempDir(), "mounts")
	rows := "proc /proc proc rw 0 0\n" +
		"user@beta:/ /beta fuse.sshfs rw 0 0\n" +
		"/dev/sda1 /mnt/data\\040disk ext4 rw 0 0\n"
	if err := os.WriteFile(table, []byte(rows), 0o600); err != nil {
		t.Fatal(err)
	}
	err := checkMounts(table, []string{"alpha", "beta", "phone"})
	if err == nil {
		t.Fatal("a mounted /beta passed")
	}
	for _, want := range []string{"/beta is mounted", "unmount it first", "bssh join again"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "/alpha") {
		t.Errorf("error %q named a member that is not mounted", err)
	}
	if err := checkMounts(table, []string{"alpha", "phone"}); err != nil {
		t.Fatalf("no mounted member: %v", err)
	}
	if err := checkMounts(filepath.Join(t.TempDir(), "absent"), []string{"beta"}); err != nil {
		t.Fatalf("no mount table: %v", err)
	}
}

// TestJoinCreateFailureNamesWhatIsLeft: when creating /<name> fails (a sudo
// prompt that cannot be answered, a link that drops), the error names the
// names still missing, not the whole list: the usage log had only "creating
// directories on NAME (run bssh join again to finish): exit status 2", which
// sent a retry over names that were already there. The member's stub
// says /alpha exists, so the error must leave it out and name /beta.
func TestJoinCreateFailureNamesWhatIsLeft(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\n" +
		"in=$(cat)\n" +
		"case \"$*\" in\n" +
		"*-s*) printf '1\\n2\\n3\\n'; exit 1;;\n" + // the create script, on stdin, fails
		"esac\n" +
		"case \"$in\" in\n" +
		"*\"for f in\"*) echo '/beta'; exit 0;;\n" + // the listing after the failure
		"esac\n" +
		"echo done free\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: "user@alpha", Kind: netfile.SSH},
		{Name: "beta", Host: "user@beta", Kind: netfile.SSH},
	}}
	err := Join(context.Background(), n, Options{})
	if err == nil {
		t.Fatal("Join with a failing create passed")
	}
	if !strings.Contains(err.Error(), "creating /beta on alpha") {
		t.Errorf("error %q does not name what is left", err)
	}
	if strings.Contains(err.Error(), "/alpha") {
		t.Errorf("error %q names /alpha, which is already there", err)
	}
}

// TestJoinTakenNameSaysWhatToDo: a /<name> that already exists (usually a
// member's home, since names are machine names) stops the join before
// anything is created, and the line says what is there and the ways out.
// "remove it" alone said nothing a person could do without deleting their
// home (stumble 2a9db2eb).
func TestJoinTakenNameSaysWhatToDo(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\n" +
		"in=$(cat)\n" +
		"case \"$in\" in\n" +
		"*'/alpha'*) echo taken done;;\n" + // /alpha exists on the member and is not a join's
		"esac\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: "user@alpha", Kind: netfile.SSH},
		{Name: "beta", Host: "user@beta", Kind: netfile.SSH},
	}}
	err := Join(context.Background(), n, Options{})
	if err == nil {
		t.Fatal("Join over a taken /alpha passed")
	}
	for _, want := range []string{"/alpha already exists on alpha", "Rename the member in home.net", "bssh join home again"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
}

// TestSSHWithinShortensOnlyTheConnectTimeout: SSHWithin is SSHRunner with a
// shorter connection bound and nothing else changed, so a check that only asks
// whether a member answers (`bssh show`) cannot wait the full join wait. It
// must still be ssh's own ConnectTimeout, not only a context: that is what cuts
// a member accepting TCP and never sending a banner.
func TestSSHWithinShortensOnlyTheConnectTimeout(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "ssh.log")
	stub := "#!/bin/sh\nprintf '%s\\n' \"$*\" > " + log + "\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	m := netfile.Machine{Name: "beta", Host: "user@host", Kind: netfile.SSH}
	if _, err := SSHWithin(m, 2*time.Second)(context.Background(), "in", "sh", "-c", "true"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ConnectTimeout=2", "BatchMode=yes", "user@host", "sh -c true"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("ssh args %q do not contain %q", got, want)
		}
	}
	if strings.Contains(string(got), "ConnectTimeout=10") {
		t.Errorf("ssh args %q keep the full wait", got)
	}
}

// TestSSHWithinReturnsAtItsWait: the wait is a promise, so a check returns at
// it even when ssh's child still holds the output pipe. ssh dies at the
// ConnectTimeout, but a ControlMaster or ProxyCommand child can outlive it,
// and cmd.Run then waits for the pipe: `bssh show` took 30 s with a stub ssh
// that left a sleeping child behind, while the README says two seconds.
func TestSSHWithinReturnsAtItsWait(t *testing.T) {
	dir := t.TempDir()
	stub := "#!/bin/sh\nsleep 30 &\nwait\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(stub), 0o700); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	m := netfile.Machine{Name: "beta", Host: "user@host", Kind: netfile.SSH}
	// The real caller's context is bounded too (`bssh show` gives the whole
	// check showWait); the stub ignores the ConnectTimeout option, so the
	// context is what ends it here.
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := SSHWithin(m, 500*time.Millisecond)(ctx, "", "true")
	if err == nil {
		t.Fatal("a stub that never answers was reported as answering")
	}
	// A killed ssh exits with "signal: killed", not the context's error, so
	// the caller's errors.Is(ctx.Err()) branch could never fire (#1064).
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error %q is not the context's deadline; callers cannot tell a timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("the check took %s, want about its wait (500ms)", elapsed)
	}
}
