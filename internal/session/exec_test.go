package session

import (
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
