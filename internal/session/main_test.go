package session

import (
	"os"
	"testing"
)

// TestMain lets the hidden holder subcommand run when a test binary is
// re-executed as it (the holder is bssh itself, and under `go test` that is
// the test binary).
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == HolderCommand {
		if err := RunHolder(os.Args[2:]); err != nil {
			_, _ = os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
