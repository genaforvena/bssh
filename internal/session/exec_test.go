package session

import (
	"strings"
	"testing"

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
		{Name: "beta", Host: "me@beta"},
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
	noLocal := &session{net: &netfile.Network{Machines: []netfile.Machine{{Name: "beta", Host: "me@beta"}}}}
	if got := noLocal.remoteDir("/home/x", beta); got != "/home/x" {
		t.Errorf("without a local member remoteDir = %q, want unchanged", got)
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
