//go:build unix

package interp

import (
	"os"
	"sync"
	"syscall"
)

// ProcessSignals is the set of signals a shell may receive from outside its
// own kill builtin: the ones which end a process when untrapped (TERM, HUP,
// QUIT, USR1, USR2, PIPE, ALRM), or which it handles itself (WINCH, CHLD).
var ProcessSignals = []os.Signal{
	syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT,
	syscall.SIGUSR1, syscall.SIGUSR2, syscall.SIGPIPE, syscall.SIGALRM,
	syscall.SIGWINCH, syscall.SIGCHLD,
}

// PendingSignals returns the RunnerOption which routes signals delivered to
// the whole process into the shell: ch must carry exactly [ProcessSignals]
// (the caller registered them with signal.Notify), and the runner takes them
// at statement boundaries as if they had been sent to $$, so a trap runs and
// an untrapped TERM still ends the shell with 128+n. Without it only signals
// sent by the shell's own kill builtin reach a trap.
func PendingSignals(ch <-chan os.Signal) func(*Runner) error {
	return func(r *Runner) error {
		var mu sync.Mutex
		var pending []uint8
		go func() {
			for s := range ch {
				sig, ok := s.(syscall.Signal)
				if !ok || sig <= 0 || sig > 64 {
					continue
				}
				mu.Lock()
				// Like sh, one pending signal of each kind is enough:
				// the trap runs once for a batch of them.
				seen := false
				for _, p := range pending {
					if p == uint8(sig) {
						seen = true
						break
					}
				}
				if !seen {
					pending = append(pending, uint8(sig))
				}
				mu.Unlock()
			}
		}()
		r.pendingSignal = func() uint8 {
			mu.Lock()
			defer mu.Unlock()
			if len(pending) == 0 {
				return 0
			}
			sig := pending[0]
			pending = pending[1:]
			return sig
		}
		return nil
	}
}
