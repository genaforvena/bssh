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
//
// An untrapped fatal signal also cancels the run's context, so the command
// it interrupts (a foreground sleep, say) is ended now, as sh ends it; a
// trapped or ignored one leaves the command alone, so its trap runs after it.
// SIGINT is the exception: it belongs to the command running, so an untrapped
// one is dropped and neither ends the shell nor fires a trap; a trapped one
// is still delivered, so its trap runs at the boundary.
func PendingSignals(ch <-chan os.Signal) func(*Runner) error {
	return func(r *Runner) error {
		// The handler reads the shell's signal state, never the Runner
		// itself: Reset rewrites every field of it at the start of each
		// Run, and shellSignal outlives that.
		ss := r.shellSignal
		var mu sync.Mutex
		var pending []uint8
		go func() {
			for s := range ch {
				sig, ok := s.(syscall.Signal)
				if !ok || sig <= 0 || sig > 64 {
					continue
				}
				// Ctrl-C belongs to the command running, not to the shell
				// (design: Terminals; row 3.5): sh and bash ignore it in
				// an interactive shell, and the command it interrupts
				// dies from the kernel's own delivery, not from here.
				// The session registers it only so its default end does
				// not kill bssh. An untrapped INT is dropped, so it can
				// neither end the session at a boundary nor cancel the
				// command; a trap the script set for it still runs.
				ss.mu.Lock()
				_, intTrapped := ss.traps[uint8(syscall.SIGINT)]
				ss.mu.Unlock()
				if sig == syscall.SIGINT && !intTrapped {
					continue
				}
				// A kernel-delivered SIGPIPE (a builtin's write to a
				// pipe whose reader is gone) is dropped here, even
				// trapped, as in dash: the shell ignores SIGPIPE
				// itself, so no trap fires and the script carries
				// on. SIGPIPE is still registered so Go's default
				// end does not kill bssh on one, and so an explicit
				// kill -PIPE $$ (handled in killOwn, never reaching
				// this channel) still ends the shell with 141
				// untrapped or runs its trap trapped, as dash does.
				if sig == syscall.SIGPIPE {
					continue
				}
				mu.Lock()
				// Like sh, one pending signal of each kind is enough:
				// the trap runs once for a batch of them.
				addPending(&pending, uint8(sig))
				mu.Unlock()
				// The shell's traps, as the trap builtin left them
				// under this lock: a trapped signal leaves the
				// command running so its trap runs at the boundary
				// after it, an untrapped fatal one ends the command
				// now, as sh ends it.
				ss.mu.Lock()
				_, trapped := ss.traps[uint8(sig)]
				c := ss.cancelRun.Load()
				ss.mu.Unlock()
				if !trapped && !ignoredByDefault(uint8(sig)) && c != nil {
					(*c)(killSignal(sig))
				}
			}
		}()
		r.pendingSignal = func() uint8 {
			mu.Lock()
			defer mu.Unlock()
			return popPending(&pending)
		}
		return nil
	}
}
