//go:build !unix

package interp

import "os"

// ProcessSignals is empty where signals are not delivered the Unix way.
var ProcessSignals []os.Signal

// PendingSignals is a no-op where signals are not delivered the Unix way.
func PendingSignals(<-chan os.Signal) func(*Runner) error {
	return func(*Runner) error { return nil }
}
