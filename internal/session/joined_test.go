package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/genaforvena/bssh/internal/join"
	"github.com/genaforvena/bssh/internal/netfile"
)

// fakeRunner answers the preflight's missing-name probe with the names the
// given member is missing, without a machine.
func fakeRunner(missing map[string]string) func(netfile.Machine) join.Runner {
	return func(m netfile.Machine) join.Runner {
		return func(_ context.Context, _, _ string, _ ...string) (string, error) {
			if m.Name == "unreachable" {
				return "", errors.New("ssh: connect: timed out")
			}
			return missing[m.Name], nil
		}
	}
}

func TestCheckJoined(t *testing.T) {
	net := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"}, {Name: "beta"},
	}}
	ctx := context.Background()

	if err := checkJoined(ctx, net, fakeRunner(map[string]string{}), nil); err != nil {
		t.Fatalf("fully joined network: %v", err)
	}

	// One member half joined: the message names the network, the missing
	// entry and the command that finishes it (row 7.3).
	err := checkJoined(ctx, net, fakeRunner(map[string]string{"beta": "alpha\n"}), nil)
	if err == nil {
		t.Fatal("half-joined network passed")
	}
	for _, want := range []string{"home is not joined yet", "beta:/alpha", "run bssh join home"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}

	// A one-machine network on this machine needs no join at all: there is
	// nothing to mount, so a missing /alpha (the name join would make) must
	// not refuse it. A remote member still needs its /<driver> and its own
	// name, since the session mounts this machine there.
	one := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	asked := false
	probe := func(netfile.Machine) join.Runner {
		return func(_ context.Context, script string, _ string, _ ...string) (string, error) {
			asked = true
			if strings.Contains(script, "alpha") {
				return "alpha\n", nil
			}
			return "", nil
		}
	}
	if err := checkJoined(ctx, one, probe, nil); err != nil {
		t.Fatalf("one-machine network on the local machine: %v", err)
	}
	remote := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"}, {Name: "beta", Host: "beta.example", Kind: netfile.SSH},
	}}
	err = checkJoined(ctx, remote, probe, nil)
	if !asked || err == nil || !strings.Contains(err.Error(), "beta:/alpha") {
		t.Fatalf("remote member without /alpha: asked=%v err=%v", asked, err)
	}

	// A member that cannot be reached is a different failure: it must not
	// pretend the network is simply unjoined.
	err = checkJoined(ctx, net, fakeRunner(map[string]string{}), nil)
	if err != nil {
		t.Fatalf("reachable network: %v", err)
	}
	// A remote member: only then can the check fail to reach it.
	err = checkJoined(ctx, &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "unreachable", Host: "192.0.2.1", Kind: netfile.SSH},
	}}, fakeRunner(map[string]string{}), nil)

	if err == nil || !strings.Contains(err.Error(), "checking unreachable") {
		t.Fatalf("unreachable member: %v", err)
	}
	// A light member is never joined: it must neither be asked nor required
	// on the others, or every network with a phone would be refused.
	withLight := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"},
		{Name: "beta", Host: "beta.example", Kind: netfile.SSH},
		{Name: "phone", Host: "adb:SERIAL", Kind: netfile.Light, ADB: "SERIAL"},
	}}
	askedFor := map[string]bool{}
	record := func(m netfile.Machine) join.Runner {
		return func(_ context.Context, script string, _ string, _ ...string) (string, error) {
			askedFor[m.Name] = true
			if strings.Contains(script, "phone") {
				return "phone\n", nil
			}
			return "", nil
		}
	}
	if err := checkJoined(ctx, withLight, record, nil); err != nil {
		t.Fatalf("network with a light member: %v", err)
	}
	if askedFor["phone"] {
		t.Error("the light member was asked to join")
	}
}

// TestLoginHint: a member that refuses the key is told what to type, and any
// other failure is left as it is (a typo in the hint would send the user to a
// join that cannot help).
func TestLoginHint(t *testing.T) {
	refused := errors.New("beta: Permission denied (publickey,password).: exit status 255")
	got := loginHint(refused, "home")
	if !strings.Contains(got.Error(), "run bssh join home") || !errors.Is(got, refused) {
		t.Fatalf("loginHint(refused) = %v", got)
	}
	other := errors.New("beta: No route to host: exit status 255")
	if got := loginHint(other, "home"); !errors.Is(got, other) || got.Error() != other.Error() {
		t.Fatalf("loginHint(other) = %v, want it unchanged", got)
	}
}

func TestCheckSSHFS(t *testing.T) {
	remote := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"}, {Name: "beta", Host: "beta.example", Kind: netfile.SSH},
	}}
	// An empty PATH cannot find sshfs; the error must say how to install it
	// (row 7.3), not merely that the executable is missing.
	t.Setenv("PATH", t.TempDir())
	err := checkSSHFS(remote)
	if err == nil {
		t.Fatal("checkSSHFS passed without sshfs")
	}
	for _, want := range []string{"sshfs is not installed", "install"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not contain %q", err, want)
		}
	}
	// A one-machine network on this machine mounts nothing and must behave
	// like sh (design rule 5): it needs no sshfs.
	one := &netfile.Network{Name: "home", Machines: []netfile.Machine{{Name: "alpha"}}}
	if err := checkSSHFS(one); err != nil {
		t.Fatalf("one-machine network without sshfs: %v", err)
	}
	// With sshfs on PATH (a stub is enough: the check only looks it up) it passes.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sshfs"), []byte("#!/bin/sh\n"), 0o755); err != nil { //nolint:gosec // a test stub
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if err := checkSSHFS(remote); err != nil {
		t.Fatalf("checkSSHFS with sshfs: %v", err)
	}
}

// TestDeadMount: a path whose stat fails with anything but not-exist is a dead
// mount, not a missing one: the usage log had "home is not joined yet
// (driver:/member missing); run bssh join home" for a dead sshfs, and that
// join cannot help (the path is taken). A plain missing path, and a readable
// one, are neither.
func TestDeadMount(t *testing.T) {
	if deadMount(filepath.Join(t.TempDir(), "nosuch")) {
		t.Error("a missing path that is not a mount is a dead mount")
	}
	if deadMount(t.TempDir()) {
		t.Error("a readable directory is a dead mount")
	}
	// A stat that never answers is given up on, not waited for forever.
	blocked := filepath.Join(t.TempDir(), "hung")
	if err := os.Mkdir(blocked, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := statWithin(blocked, time.Second); err != nil {
		t.Fatalf("statWithin of a real directory: %v", err)
	}
}

// TestCheckJoinedSkipsOfflineMember: the missing-name script never asks about
// a member already known to be offline. Its /<name> is a dead mount (the owner
// hit 30 s per `bssh home 'echo hi'`, #784): the stat in the script hangs, and
// the dead-mount error that follows blames a mount the user cannot clear
// without admin.
func TestCheckJoinedSkipsOfflineMember(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "driver", Host: "local", Kind: netfile.Local},
		{Name: "sleepy", Host: "sleepy.example", Kind: netfile.SSH},
	}}
	scripts := map[string]string{}
	record := func(m netfile.Machine) join.Runner {
		return func(_ context.Context, script string, _ string, _ ...string) (string, error) {
			scripts[m.Name] = script
			return "", nil
		}
	}
	if err := checkJoined(context.Background(), n, record, map[string]bool{"sleepy": true}); err != nil {
		t.Fatalf("checkJoined with an offline member: %v", err)
	}
	for member, script := range scripts {
		if strings.Contains(script, "/sleepy") {
			t.Errorf("%s's check stats /sleepy, a dead mount while it is offline: %q", member, script)
		}
	}
}

// TestCheckJoinedDeadMountIsOneLine (DM #1275): a command's `cd /router` said
// only "unmount it: fusermount3 -uz /router", while `bssh show` and the docs
// added "a mind's wake cannot unmount: ask the owner". checkJoined wrote its
// own copy; now every place asks deadMountError, so the wake's line is the
// same as show's.
func TestCheckJoinedDeadMountIsOneLine(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"}, {Name: "beta"},
	}}
	orig := deadMountAt
	deadMountAt = func(p string) string {
		if p == "/alpha" {
			return deadMountError{name: "alpha"}.Error()
		}
		return ""
	}
	defer func() { deadMountAt = orig }()
	for _, noJoin := range []string{"", "1"} {
		t.Setenv("BSSH_NO_JOIN", noJoin)
		err := checkJoined(context.Background(), n, fakeRunner(map[string]string{"beta": "alpha\n"}), nil)
		if err == nil {
			t.Fatalf("BSSH_NO_JOIN=%q: a dead mount at /alpha was accepted", noJoin)
		}
		want := deadMountError{name: "alpha"}.Error()
		if err.Error() != want {
			t.Errorf("BSSH_NO_JOIN=%q: checkJoined = %q, want %q", noJoin, err, want)
		}
		if noJoin != "" && !strings.Contains(err.Error(), "ask the owner") {
			t.Errorf("in a wake the line does not say whom to ask: %q", err)
		}
	}
}

// TestNotJoinedErrorNamesOwnerInWake: the not-joined failure is a typed error
// carrying the missing names, and in a mind's wake (BSSH_NO_JOIN=1) its hint
// does not send the reader to a join that bssh itself refuses there (#843:
// the error told a wake to "run bssh join").
func TestNotJoinedErrorNamesOwnerInWake(t *testing.T) {
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha"}, {Name: "beta"},
	}}
	t.Setenv("BSSH_NO_JOIN", "")
	err := checkJoined(context.Background(), n, fakeRunner(map[string]string{"beta": "alpha\n"}), nil)
	var notJoined *NotJoinedError
	if !errors.As(err, &notJoined) {
		t.Fatalf("checkJoined = %v (%T); want *NotJoinedError", err, err)
	}
	if want := []string{"beta:/alpha"}; len(notJoined.Missing) != 1 || notJoined.Missing[0] != want[0] {
		t.Errorf("Missing = %v; want %v", notJoined.Missing, want)
	}
	if !strings.HasSuffix(err.Error(), "run bssh join home") {
		t.Errorf("outside a wake: %q; want it to end with the join command", err)
	}

	t.Setenv("BSSH_NO_JOIN", "1")
	err = checkJoined(context.Background(), n, fakeRunner(map[string]string{"beta": "alpha\n"}), nil)
	if !errors.As(err, &notJoined) {
		t.Fatalf("in a wake: %v; want *NotJoinedError", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "owner") || !strings.Contains(msg, "BSSH_NO_JOIN=1") {
		t.Errorf("in a wake: %q; want it to say join is the owner's act", msg)
	}
}
