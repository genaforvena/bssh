package session

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/genaforvena/bssh/internal/netfile"
)

// TestCommandRunOnUnjoinedNetworkNamesThePath: the join preflight is for a
// bare shell, the person about to explore. A COMMAND run that never touches an
// unjoined member runs, and one that does gets the per-path join line docs
// promise (daily-use: a redirect inside the quoted line names the member),
// instead of the whole network's refusal before the path is opened (#1090:
// `bssh demo "echo hi > /you2/x"` said only `demo is not joined yet`).
func TestCommandRunOnUnjoinedNetworkNamesThePath(t *testing.T) {
	t.Setenv("BSSH_NO_JOIN", "")
	t.Setenv("BSSH_SKIP", "")
	n := &netfile.Network{Name: "home", Machines: []netfile.Machine{
		{Name: "alpha", Host: ""},
		{Name: "beta", Host: ""},
	}}
	for _, tc := range []struct {
		name    string
		command string
		want    string
		notWant string
	}{
		{
			// A command touching no member is not refused for one.
			name:    "no member touched",
			command: "echo hi",
			want:    "hi",
		},
		{
			// The redirect target is under a member whose /<name> is not
			// here: the path's own line names join, as cd /beta does.
			name:    "redirect to an unjoined member",
			command: "echo hi > /beta/x",
			want:    "cannot create /beta/x: beta is a machine of home, but /beta is not here",
			notWant: "is not joined yet",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			err := Run(context.Background(), n, Options{
				In: strings.NewReader(""), Command: tc.command,
				Out: &out, Err: &errOut, Log: io.Discard,
			})
			got := errOut.String() + out.String()
			if !strings.Contains(got, tc.want) {
				t.Errorf("output = %q, want it to contain %q (err %v)", got, tc.want, err)
			}
			if tc.notWant != "" && strings.Contains(got, tc.notWant) {
				t.Errorf("output = %q, want no %q", got, tc.notWant)
			}
		})
	}
}
