package main

import (
	"os"
	"testing"
)

// TestMain keeps every runMain in this package out of the owner's real usage
// log. runMain records each run, so one test that forgets BSSH_STATE_DIR
// writes its runs into ~/.local/state/bssh -- that is how "no network
// -test.testlogfile=..." reached the owner's log. A test that wants to read
// the log sets BSSH_STATE_DIR itself (t.Setenv overrides this).
func TestMain(m *testing.M) {
	if os.Getenv("BSSH_STATE_DIR") == "" {
		dir, err := os.MkdirTemp("", "bssh-test-state")
		if err != nil {
			panic(err)
		}
		if err := os.Setenv("BSSH_STATE_DIR", dir); err != nil {
			panic(err)
		}
		code := m.Run()
		_ = os.RemoveAll(dir)
		os.Exit(code)
	}
	os.Exit(m.Run())
}
