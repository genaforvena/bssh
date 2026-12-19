package main

import (
	"strings"
	"testing"
)

// TestUsageNegativeSinceIsNamed: `--since -24h` is a valid duration to the
// flag package, but a negative span keeps no run, so bssh summarized nothing
// and said nothing about the flag: the reader could not tell it from an
// empty log. It is a mistake in the same shape as any other bad --since
// value, so it gets the one sentence that names --since and the value,
// written either way (`--since X`, `--since=X`, `-since X`).
func TestUsageNegativeSinceIsNamed(t *testing.T) {
	t.Setenv("BSSH_CONFIG_DIR", t.TempDir())
	t.Setenv("BSSH_STATE_DIR", t.TempDir())
	for _, args := range [][]string{
		{"usage", "--since", "-24h"},
		{"usage", "--since=-24h"},
		{"usage", "-since", "-24h"},
	} {
		var code int
		errOut := captureStderr(t, func() { code = runMain(args) })
		if code != 1 {
			t.Errorf("bssh %s exited %d, want 1", strings.Join(args, " "), code)
		}
		if !strings.Contains(errOut, `--since wants a duration, not "-24h"`) {
			t.Errorf("bssh %s said %q; want a sentence naming --since and the value", strings.Join(args, " "), errOut)
		}
	}
}
