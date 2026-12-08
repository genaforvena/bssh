package session

import (
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

func TestRemoteDir(t *testing.T) {
	// The shell stands on the driver, mesh-home, which is a member of both
	// networks: one where it is local, one where it is only reachable by SSH.
	net := &netfile.Network{Machines: []netfile.Machine{
		{Name: "mesh-home", Host: ""},
		{Name: "imac", Host: "ilya@imac"},
	}}
	s := &session{net: net}
	var imac, meshHome member
	for _, m := range s.members() {
		switch m.name {
		case "imac":
			imac = m
		case "mesh-home":
			meshHome = m
		}
	}

	for _, tc := range []struct {
		dir  string
		m    member
		want string
	}{
		// Under a member's tree: the same path there.
		{"/imac/tmp", imac, "/imac/tmp"},
		{"/mesh-home/etc", imac, "/mesh-home/etc"},
		// On the driver, outside every member's tree: reach it at /<driver>.
		{"/home/x", imac, "/mesh-home/home/x"},
		{"/", imac, "/mesh-home/"},
		// On the local machine itself: unchanged.
		{"/home/x", meshHome, "/home/x"},
	} {
		if got := s.remoteDir(tc.dir, tc.m); got != tc.want {
			t.Errorf("remoteDir(%q, %s) = %q, want %q", tc.dir, tc.m.name, got, tc.want)
		}
	}

	// No local member: there is no /<driver> mount to map into.
	noLocal := &session{net: &netfile.Network{Machines: []netfile.Machine{{Name: "imac", Host: "ilya@imac"}}}}
	if got := noLocal.remoteDir("/home/x", imac); got != "/home/x" {
		t.Errorf("without a local member remoteDir = %q, want unchanged", got)
	}
}
