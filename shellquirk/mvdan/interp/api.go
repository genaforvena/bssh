// Copyright (c) 2017, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

// Package interp implements an interpreter to execute shell programs
// parsed by the [syntax] package as either [syntax.LangBash]
// or [syntax.LangPOSIX], behaving like Bash as a result.
// Other language variants, such as [syntax.LangZsh], are not supported.
// Output may differ from Bash in style or cosmetic choices, like `declare -p`.
//
// Scripts run without a system shell, so they work on any platform including Windows.
// Handlers such as [ExecHandler], [OpenHandler], and [ReadDirHandler2]
// replace how programs are executed and files are accessed,
// allowing scripts to be controlled or run against virtual filesystems.
// The [mvdan.cc/sh/x/coreutils] package provides portable
// implementations of common utilities like cat, cp, and find.
//
// Note that hanlders do not provide a sandbox or any other sort of OS-level isolation.
// For example, an [OpenHandler] refusing access to the /etc directory
// can be foiled by [ExecHandler] allowing access to external programs like cat.
// Expansions and the values of variables are limited in size; see [expand].
// Scripts can still use unbounded memory or time over many commands.
//
// The interpreter currently aims to behave like a non-interactive shell,
// which is how most shells run scripts, and is more useful to machines.
// In the future, it may gain an option to behave like an interactive shell.
package interp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	mathrand "math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/syntax"
)

// A Runner interprets shell programs. It can be reused, but it is not safe for
// concurrent use. Use [New] to build a new Runner.
//
// Note that writes to Stdout and Stderr may be concurrent if background
// commands are used. If you plan on using an [io.Writer] implementation that
// isn't safe for concurrent use, consider a workaround like hiding writes
// behind a mutex.
//
// Runner's exported fields are meant to be configured via [RunnerOption];
// once a Runner has been created, the fields should be treated as read-only.
type Runner struct {
	// Env specifies the initial environment for the interpreter, which must
	// not be nil. It can only be set via [Env].
	//
	// If it includes a TMPDIR variable describing an absolute directory,
	// it is used as the directory in which to create temporary files needed
	// for the interpreter's use, such as named pipes for process substitutions.
	// Otherwise, [os.TempDir] is used.
	Env expand.Environ

	// writeEnv overlays [Runner.Env] so that we can write environment variables
	// as an overlay.
	writeEnv *overlayEnviron

	// Dir specifies the working directory of the command, which must be an
	// absolute path. It can only be set via [Dir].
	//
	// TODO(v4): on Windows, Dir, PWD, tilde expansion, and glob results use
	// backslashes, and some paths are split on them, even though a backslash
	// is the shell's escape character. Like busybox-w32, always use
	// slash-separated paths with a volume prefix such as C:/foo or //srv/share,
	// treating backslashes only as escapes, and convert at the OS boundary.
	// Environment values imported from the OS stay as-is; see the TODO on
	// [expand.Config.ReadDir2] for the globbing side. [internal.PathsFor]
	// already applies this model to a virtual filesystem's Unix paths.
	Dir string

	// tempDir is either $TMPDIR from [Runner.Env], or [os.TempDir].
	tempDir string

	// umask is the file mode creation mask, as set by the umask builtin.
	// The shell starts with the process mask, like sh and bash.
	umask os.FileMode

	// umaskOnce locks the process mask while the umask builtin changes it:
	// the mask is process-wide, so it is read and set under this lock.
	umaskOnce *sync.Mutex
	// umaskSaved is the process mask a subshell found when it started, so
	// that its exit puts back what it changed: a subshell's `umask` does not
	// leak to its parent, as under sh and bash.
	umaskSaved *os.FileMode

	// Params are the current shell parameters, e.g. from running a shell
	// file or calling a function. Accessible via the $@/$* family of vars.
	// It can only be set via [Params].
	Params []string

	// Separate maps - note that bash allows a name to be both a var and a
	// func simultaneously.
	// Vars is mostly superseded by Env at this point.
	// TODO(v4): remove these, and unexport Env, Dir, and Params above
	// in favor of methods.

	Vars  map[string]expand.Variable
	Funcs map[string]*syntax.Stmt

	alias map[string]alias

	// sharedFuncs and sharedAlias are set when Funcs and alias are shared
	// with a parent shell; see [Runner.subshell].
	sharedFuncs, sharedAlias bool

	// callHandler is a function allowing to replace a simple command's
	// arguments. It may be nil.
	callHandler CallHandlerFunc

	// execHandler is responsible for executing programs. It must not be nil.
	execHandler ExecHandlerFunc

	// execMiddlewares grows with calls to [ExecHandlers],
	// and is used to construct execHandler when Reset is first called.
	// The slice is needed to preserve the relative order of middlewares.
	execMiddlewares []func(ExecHandlerFunc) ExecHandlerFunc

	// execHandlerIsDefault records whether execHandler is [DefaultExecHandler]
	// with no middleware, in which case background statements can expect it
	// to report a started process via [Runner.reportBgStart].
	execHandlerIsDefault bool

	// cmdPaths remembers where each bare command name was found, as sh's
	// hash table does: the hash and type builtins list it, and a command
	// runs from there until the entry is dropped. A nil map means no
	// lookup has happened yet. reset mutates it in place, as subshells
	// share it with their parent.
	cmdPaths map[string]string

	// openHandler is a function responsible for opening files. It must not be nil.
	openHandler OpenHandlerFunc
	// offlineIsPathError, when set, tells whether a PathError from the open
	// handler is the caller's own message (an offline member, a lazy mount)
	// rather than an OS error: its text is printed as given, not worded as
	// dash words a redirect's open error.
	offlineIsPathError func(*os.PathError) bool

	// readDirHandler is a function responsible for reading directories during
	// glob expansion. It must be non-nil.
	readDirHandler ReadDirHandlerFunc2

	// statHandler is a function responsible for getting file stat. It must be non-nil.
	statHandler StatHandlerFunc

	// accessHandler is a function responsible for checking file access. It must be non-nil.
	accessHandler AccessHandlerFunc

	// procSubstHandler is a function responsible for setting up process
	// substitutions. It must be non-nil.
	procSubstHandler ProcSubstHandlerFunc

	// holds are held by the statements being run here or by a parent;
	// see [stmtHold]. Only a background subshell acquires its own.
	holds []*stmtHold

	// procSubsts tracks this runner's active process substitutions;
	// see [procSubstRegistry]. It must be non-nil.
	procSubsts *procSubstRegistry

	stdin  stdinFile // e.g. the read end of a pipe
	stdout io.Writer
	stderr io.Writer

	// outErr is the first error a write to stdout returned, kept by
	// [Runner.writeOut] so a builtin can report it as dash does.
	outErr error

	// closedOut is set by `exec 1>&-`: dash keeps descriptor 1 closed, so
	// a builtin's later write fails with "I/O error" rather than vanishing
	// into io.Discard. A plain `echo x >&-` is not this: that redirection
	// is undone after the one command.
	closedOut bool

	ecfg *expand.Config
	ectx context.Context // just so that Runner.Subshell can use it again

	// didReset remembers whether the runner has ever been reset. This is
	// used so that Reset is automatically called when running any program
	// or node for the first time on a Runner.
	didReset bool

	usedNew bool

	filename string // only if Node was a File

	// rand is the pseudo-random number generator behind the RANDOM variable,
	// only set once RANDOM has been assigned to in order to seed it.
	rand *mathrand.Rand

	// >0 to break or continue out of N enclosing loops
	breakEnclosing, contnEnclosing int

	inLoop   bool
	inFunc   bool
	inSource bool
	// scriptMode, set via [Script], makes fatal errors exit the shell
	// instead of abandoning the rest of the line: POSIX requires a
	// non-interactive shell to exit on a special-builtin error, an
	// expansion error, or a failed assignment. Interactive runners
	// leave it false and resume at the next line, like Bash.
	scriptMode bool
	// incremental is set while a caller runs a program in pieces, one
	// statement sequence at a time: the EXIT trap and the files kept by
	// exec belong to the program's end, not to each piece's. See
	// [Runner.Incremental] and [Runner.EndProgram].
	incremental  bool
	handlingTrap bool // whether we're currently in a trap callback

	// inSubshell is set for a runner made by [Runner.subshell], which runs
	// an EXIT trap at its own exit; the top-level shell runs one too, in
	// [Runner.Run]. See [Runner.exitSubshell].
	inSubshell bool

	// trapStop is set when `return` or `exit` ended a trap body early: the
	// rest of the body is abandoned, and [Runner.trapCallback] decides what
	// the status means for the trap.
	trapStop bool

	// curLine is the line of the statement being run, and curStmt its
	// first token, so that a builtin's error can be prefixed with where it
	// happened ("bssh: 3:"), as sh does. curLine is 0 when the program is
	// not a parsed file, such as one line typed at a prompt.
	curLine uint
	curStmt syntax.Pos

	// verboseLine is the last line scriptStmts echoed for `set -v`, so that
	// a statement spanning lines is echoed once; see [Runner.verboseEcho].
	verboseLine uint

	// hasTTY says the shell's input is a terminal, which job control
	// (`set -m`) needs; see [Runner.SetMonitor].
	hasTTY bool

	// callDepth counts the nested function calls and sourced files,
	// and evalDepth the nested eval calls,
	// to stop infinite recursion before it overflows the Go stack.
	callDepth, evalDepth int

	// stmtDepth counts the nested statements being run, including via
	// function calls or command substitutions, as well as the nesting of
	// test expressions and expansions surrounding them,
	// to stop deep nesting or recursion before it overflows the Go stack.
	stmtDepth int

	// source is the program's text when the caller kept it, so that an
	// error can quote an expression as written; see [Source].
	source string

	// aliasSeq numbers the parse units of the running shell, one text
	// parsed at a time: a script line, a function body, an eval string.
	// sh substitutes an alias only for text parsed after the alias was
	// defined, so aliasParse is the unit of the text being executed now,
	// and aliasExec the unit of the top-level command running, which a
	// function body shares with its definition; see [Runner.cmd].
	aliasSeq, aliasParse, aliasExec uint64
	// funcUnit maps each function body to the parse unit it was defined
	// in, as a body is parsed once, at its definition.
	funcUnit map[*syntax.Stmt]uint64

	// testNumErr is set by a numeric test such as `[ 1 -eq x ]` whose
	// operand is not a number: the test fails with status 2, and sh
	// reports only the first bad operand of the expression.
	testNumErr bool
	// testNumName is the builtin which ran that test, "[" or "test", as
	// sh names it in front of "Illegal number".
	testNumName string

	// track if a sourced script set positional parameters
	sourceSetParams bool

	// noErrExit prevents failing commands from triggering [optErrExit],
	// such as the condition in a [syntax.IfClause], or a subshell whose
	// status is tested by && or || (POSIX XCU 2.8.1): errexit inside it is
	// ignored, so it is inherited by its subshells too.
	noErrExit bool

	// The current and last exit statuses. They can only be different if
	// the interpreter is in the middle of running a statement. In that
	// scenario, 'exit' is the status for the current statement being run,
	// and 'lastExit' corresponds to the previous statement that was run.
	exit     exitStatus
	lastExit exitStatus

	lastExpandExit exitStatus // used to surface exit statuses while expanding fields

	// bgProcs holds all background shells spawned by this runner.
	// As they run as goroutines rather than forked processes, they have
	// fake PIDs; see [bgProc.id].
	//
	// Note that each shell only tracks its direct children;
	// subshells do not share nor inherit the background PIDs they can wait for.
	bgProcs []bgProc

	// pendingChld holds the status of each foreground child which has
	// finished since the last CHLD trap run, oldest first: sh runs the CHLD
	// trap before the next statement for a foreground command too, with $?
	// set to the child's status, once per finish.
	pendingChld []uint8

	// bgJobs counts the goroutines for background shells and process
	// substitutions, which may outlive [Runner.Run]; see [Runner.WaitBackground].
	// Copies made via [Runner.Subshell] have their own, as they may start
	// jobs while this runner waits, and so does a job, to wait for the jobs
	// started within it. It must be non-nil.
	bgJobs *sync.WaitGroup

	// jobsCtx, when non-nil, is the context which ends background jobs
	// instead of the one given to Run; see [BackgroundContext].
	jobsCtx context.Context

	// pipeProcSubsts holds the done channels of the process substitutions
	// started by the last command of a pipeline, which runs in a subshell.
	// They are not jobs of this shell, but a plain wait still waits for them.
	pipeProcSubsts []chan struct{}

	// bgStarted is non-nil when this runner is a background subshell
	// whose statement may amount to starting one external program;
	// the runner reports through it once via [Runner.reportBgStart].
	bgStarted chan int

	// bgDropHolds is set on a background job until its statement has set
	// its standard streams; see [Runner.dropUnusedHolds].
	bgDropHolds bool

	// execHolds are only used by the current simple command;
	// see [Runner.execStarted].
	execHolds []*stmtHold
	// fdTable holds the files open on descriptors above 2, set by
	// "exec N>file" and copied by "N>&M" or "N<&M". The shell closes
	// them when it exits; a subshell gets its own copy.
	fdTable map[int]*os.File
	// fdUndo records this statement's fdTable changes, undone after it
	// unless "exec" keeps them.
	fdUndo []fdUndo

	// cmdSubst is the innermost command substitution this runner is within,
	// if any, which stops the runner once it fails; see [Runner.stop].
	cmdSubst *cmdSubstWriter

	opts runnerOpts

	origDir        string
	origParams     []string
	origOpts       runnerOpts
	origScriptMode bool
	origStdin      stdinFile
	origStdout     io.Writer
	origStderr     io.Writer

	// Most scripts don't use pushd/popd, so make space for the initial PWD
	// without requiring an extra allocation.
	dirStack     []string
	dirBootstrap [1]string

	optState getopts

	// keepRedirs is set by "exec" so that its statement's redirections
	// apply to the current shell, and not just the command.
	// It is consumed by the enclosing statement once it finishes.
	keepRedirs bool

	// keptFiles holds the files opened by redirections which were kept
	// by "exec", to be closed when the shell or subshell exits.
	// TODO: close a file once "exec" replaces it, like other shells do.
	keptFiles []*stmtHold

	// disabledBuiltins holds the names turned off by `enable -n`, which are
	// then looked up as external commands like bash does.
	disabledBuiltins map[string]bool

	// history is the shell's history list, shared with the interactive
	// line editor when the caller sets one (see [History]); nil otherwise.
	history *History

	// Signal callbacks: the EXIT and ERR traps,
	// and the ones on signals, keyed by signal number. An ignored signal
	// (trap '') has an empty callback and is still listed, unlike a
	// signal restored to its default, which is absent.
	callbackErr  string
	callbackExit string
	errIgnored   bool
	exitIgnored  bool
	sigTrap      map[uint8]string

	// stmtPending holds the signals which arrived while a statement ran;
	// their traps run at the next statement boundaries, one per boundary,
	// in ascending order, as sh does, rather than in the middle of the
	// statement.
	stmtPending []uint8

	// pendingSignal, when set, is how a signal delivered to the whole
	// process reaches the shell: the process signal handler records it
	// there, and the runner takes it at a statement boundary as if
	// `kill -sig $$` had been sent. It reads pending and clears what it
	// takes, and returns 0 when nothing waits. See [shellSignal].
	pendingSignal func() uint8

	// shellSignal is shared by the shell and every subshell it starts: they
	// are goroutines of one process, so a signal sent to $$ reaches the
	// shell whichever runner sent it, as it does in sh. See [shellSignal].
	shellSignal *shellSignal
}

// exitStatus holds the state of the shell after running one command.
// Beyond the exit status code, it also holds whether the shell should return or exit,
// as well as any Go error values that should be given back to the user.
type exitStatus struct {
	// code is the exit status code.
	// When code is zero, err must be nil.
	code uint8

	// TODO: consider an enum, as only one of these should be set at a time
	returning bool // whether the current function `return`ed
	// sourced is set with returning when a sourced file returned, so
	// script mode does not treat the return's status as a special
	// builtin error; the dot builtin clears it.
	sourced bool
	// trapReturn is set with returning when a trap body's `return` made it:
	// in the EXIT trap the status is not the shell's, and in a signal trap it
	// ends the shell like `exit`.
	trapReturn bool
	exiting    bool // whether the current shell is exiting
	// shellExiting is set with exiting when the whole shell exits, rather
	// than only a subshell: a subshell runs its EXIT trap, the shell does
	// not run it twice.
	shellExiting bool
	fatalExit    bool // whether the current shell is exiting due to a fatal error; err below must not be nil

	// discarding is set along with exiting when an error abandons the
	// commands being run without exiting the shell; see [Runner.scriptStmts].
	discarding bool

	// err holds the error information for a non-zero exit status code or fatal error.
	// Used so that running a single statement with a custom handler
	// which returns a non-fatal Go error, such as a Go error wrapping [NewExitStatus],
	// can be returned by [Runner.Run] without being lost entirely.
	err error
}

// clear sets the exit status code and error to zero, as long as the exit status
// was not set by `return`, `exit`, or a fatal error.
func (e *exitStatus) clear() {
	if e.returning || e.exiting || e.fatalExit {
		return
	}
	e.code = 0
	e.err = nil
}

func (e *exitStatus) ok() bool { return e.code == 0 }

// oneIf sets the exit status code to 1 if b is true.
// Note that it assumes the exit status hasn't been set yet,
// meaning that [exitStatus.code] and [exitStatus.err] are zero values.
func (e *exitStatus) oneIf(b bool) {
	if b {
		e.code = 1
	}
}

// discard fails the current command and abandons the rest of its line,
// unless the shell is already exiting.
func (e *exitStatus) discard() {
	if e.exiting && !e.discarding {
		return
	}
	e.code = 1
	e.exiting = true
	e.discarding = true
}

func (e *exitStatus) fatal(err error) {
	if e.fatalExit || err == nil {
		return
	}
	e.exiting = true
	e.fatalExit = true
	e.err = err
	if e.code == 0 {
		e.code = 1
	}
}

func (e *exitStatus) fromHandlerError(err error) {
	if err == nil {
		return
	}
	if se, ok := errors.AsType[*ExitError](err); ok {
		e.code = se.status
		e.exiting = true
		if se.fatal {
			e.fatalExit = true
			e.err = err
		}
	} else if exit, ok := errors.AsType[errBuiltinExitStatus](err); ok {
		*e = exitStatus(exit)
	} else if es, ok := errors.AsType[ExitStatus](err); ok {
		e.err = err
		e.code = uint8(es)
	} else {
		e.fatal(err) // handler's custom fatal error
	}
}

type bgProc struct {
	// closed when the background process finishes,
	// after which point the result fields below are set.
	done chan struct{}

	exit *exitStatus

	// id is what $! expands to: a fake PID such as "g1", 1-indexed and
	// prefixed to distinguish it from real PIDs on the host operating
	// system, or the real process ID once started delivers a non-zero one.
	// Read it via [Runner.bgProcID].
	id string

	// procSubst is set for a process substitution rather than a job.
	procSubst bool

	// started, when non-nil, delivers the report from [Runner.reportBgStart]:
	// the process ID when the background statement started exactly one
	// external program, and zero otherwise.
	started chan int

	// The fields below are only set for jobs; see jobs.go.

	num    int                     // the job number, starting at 1
	stmt   *syntax.Stmt            // the statement run in the background
	cancel context.CancelCauseFunc // used by kill, as a job is a goroutine
	hidden bool                    // disowned, or finished and reported
	// waited is set once the wait builtin has collected this job: sh
	// forgets it then, freeing its number for the next background job.
	waited   bool
	notified bool // listed as running; see jobs -n
	// chldSeen reports that a CHLD trap has run for this job's completion,
	// so a batch of finishes coalesces into one trap run like the signal.
	chldSeen bool
}

// newBgProc returns a background job with the next fake PID.
//
// Like dash's makejob, a job a wait has collected is dropped here, reusing
// its number: it is listed by jobs until then, but the next background job
// takes its place, so `wait %1` twice waits on two different jobs. dash
// takes the lowest free number, not one past the highest in use, so after
// `wait %1` the next job is %1 again, not %3.
func (r *Runner) newBgProc() bgProc {
	used := make(map[int]bool)
	for _, bg := range r.jobList() {
		if bg.waited {
			bg.hidden = true
			continue
		}
		used[bg.num] = true
	}
	num := 1
	for used[num] {
		num++
	}
	return bgProc{
		done: make(chan struct{}),
		exit: new(exitStatus),
		id:   "g" + strconv.Itoa(len(r.bgProcs)+1),
		num:  num,
	}
}

// bgProcID returns what $! expands to for a background job,
// waiting for the job's report first when one is pending;
// see [Runner.reportBgStart].
func (r *Runner) bgProcID(bg *bgProc) string {
	if bg.started != nil {
		if pid := <-bg.started; pid != 0 {
			bg.id = strconv.Itoa(pid)
		}
		bg.started = nil
	}
	return bg.id
}

// lookupBgProc finds a background job by a string that $! expanded to.
func (r *Runner) lookupBgProc(arg string) (*bgProc, bool) {
	// Iterate backwards so that, if the OS reused a PID,
	// we find the most recent background job.
	for i := range slices.Backward(r.bgProcs) {
		if bg := &r.bgProcs[i]; r.bgProcID(bg) == arg {
			return bg, true
		}
	}
	return nil, false
}

type alias struct {
	args  []*syntax.Word
	blank bool
	unit  uint64 // the parse unit which defined it
}

// String returns the alias value as printed by `alias` and `type`.
func (a alias) String() string {
	var sb strings.Builder
	if len(a.args) > 0 {
		syntax.NewPrinter().Print(&sb, &syntax.CallExpr{Args: a.args})
	}
	if a.blank {
		sb.WriteByte(' ')
	}
	return sb.String()
}

// New creates a new Runner, applying a number of options. If applying any of
// the options results in an error, it is returned.
//
// Any unset options fall back to their defaults. For example, not supplying the
// environment falls back to the process's environment, and not supplying the
// standard output writer means that the output will be discarded.
func New(opts ...RunnerOption) (*Runner, error) {
	r := &Runner{
		usedNew:              true,
		execHandlerIsDefault: true,
		openHandler:          DefaultOpenHandler(),
		readDirHandler:       DefaultReadDirHandler2(),
		statHandler:          DefaultStatHandler(),
		accessHandler:        DefaultAccessHandler(),
		procSubstHandler:     DefaultProcSubstHandler(),
		procSubsts:           &procSubstRegistry{},
		bgJobs:               new(sync.WaitGroup),
		shellSignal:          &shellSignal{cancelRun: new(atomic.Pointer[context.CancelCauseFunc])},
		umaskOnce:            new(sync.Mutex),

		// Options like Params("-o") may print before StdIO is applied.
		stdout: io.Discard,
		stderr: io.Discard,
	}
	r.dirStack = r.dirBootstrap[:0]
	// turn "on" the default Bash options
	for i, opt := range bashOptsTable {
		r.opts[len(posixOptsTable)+i] = opt.defaultState
	}

	for _, opt := range opts {
		if err := opt(r); err != nil {
			return nil, err
		}
	}

	// Set the default fallbacks, if necessary.
	if r.Env == nil {
		Env(nil)(r)
	}
	if r.Dir == "" {
		if err := Dir("")(r); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// RunnerOption can be passed to [New] to alter a [Runner]'s behaviour.
// It can also be applied directly on an existing Runner,
// such as interp.Params("-e")(runner) or interp.StdIO(nil, w, w)(runner).
//
// Note that [Env] only takes effect the next time that the runner is reset,
// as [Runner.Reset] derives state from it, such as the variables. Since running
// a node only resets a runner the first time around, applying it after a run
// requires an explicit reset.
type RunnerOption func(*Runner) error

// TODO(v4): with an options struct, [Env] cannot be applied after a reset,
// where it is silently held back until the next one.

// Env sets the interpreter's environment. If nil, a copy of the current
// process's environment is used.
func Env(env expand.Environ) RunnerOption {
	return func(r *Runner) error {
		if env == nil {
			env = expand.ListEnviron(os.Environ()...)
		}
		r.Env = env
		return nil
	}
}

// Dir sets the interpreter's working directory. If empty, the process's current
// directory is used.
//
// After a reset, such as on a copy made by [Runner.Subshell], it acts like the
// cd builtin, resolving a relative path against the current directory and
// updating PWD and OLDPWD. [Runner.Reset] restores the initial directory.
func Dir(path string) RunnerOption {
	return func(r *Runner) error {
		path := path // the option may be applied more than once
		if path == "" {
			wd, err := os.Getwd()
			switch {
			case err == nil:
				path = wd
			case runtime.GOOS == "js":
				// js/wasm has no working directory; virtual
				// filesystems set Runner.Dir themselves
				path = "/"
			default:
				return fmt.Errorf("could not get current dir: %w", err)
			}
		} else if !r.didReset {
			var err error
			if path, err = filepath.Abs(path); err != nil {
				return fmt.Errorf("could not get absolute dir: %w", err)
			}
			info, err := os.Stat(path)
			if err != nil {
				return fmt.Errorf("could not stat: %w", err)
			}
			if !info.IsDir() {
				return fmt.Errorf("%s is not a directory", path)
			}
		}
		if !r.didReset {
			r.Dir = path
			return nil
		}
		path, err := r.checkDir(context.Background(), path)
		if err != nil {
			return err
		}
		for _, name := range [...]string{"PWD", "OLDPWD"} {
			if _, vr := r.resolveName(name); vr.ReadOnly {
				return fmt.Errorf("%s: %w", name, errReadOnly)
			}
		}
		r.setDir(path)
		return nil
	}
}

// TTY says the shell's standard input is a terminal, so that `set -m` can
// turn on job control; see [Runner.SetMonitor].
func TTY(enabled bool) RunnerOption {
	return func(r *Runner) error {
		r.hasTTY = enabled
		return nil
	}
}

// Interactive configures the interpreter to behave like an interactive shell,
// akin to Bash. Currently, this only enables the expansion of aliases,
// but later on it should also change other behavior.
func Interactive(enabled bool) RunnerOption {
	return func(r *Runner) error {
		r.opts[optExpandAliases] = enabled
		return nil
	}
}

// Script configures the interpreter to behave like a non-interactive shell
// running a script: a special-builtin error, an expansion error, or a
// failed assignment exits the shell (POSIX fatality) instead of abandoning
// the rest of the line and carrying on, as an interactive shell does.
// bssh sets it for every non-terminal run; the terminal keeps line mode.
func Script(enabled bool) RunnerOption {
	return func(r *Runner) error {
		r.scriptMode = enabled
		return nil
	}
}

// Source sets the program's text, so that an error can quote part of it
// exactly as it was written, as sh does for an arithmetic expansion
// (`arithmetic expression: division by zero: "1 % 0"`). It is the text the
// next [Runner.Run] program was parsed from, or empty when unknown.
func Source(text string) RunnerOption {
	return func(r *Runner) error {
		r.source = text
		return nil
	}
}

// BackgroundContext sets the context which background jobs follow, so that they
// outlive the context given to [Runner.Run], such as one for each line typed at
// an interactive prompt. Like in an interactive shell, interrupting a command
// then stops neither the jobs it started nor those started earlier.
// The jobs still see the values of the context given to Run.
//
// To stop the jobs, including disowned ones, cancel ctx and call
// [Runner.WaitBackground]. They exit with status 129, like jobs sent SIGHUP
// when a terminal hangs up.
// Process substitutions still follow the context given to Run, as they are
// part of the command which uses them.
func BackgroundContext(ctx context.Context) RunnerOption {
	return func(r *Runner) error {
		r.jobsCtx = ctx
		return nil
	}
}

// TODO(v4): split the "set" options into [PosixOpts], mirroring [BashOpts],
// leaving Params for the positional parameters alone. Accepting both means that
// Params with user-supplied arguments can set options by accident.

// Params populates the shell options and parameters. For example, Params("-e",
// "--", "foo") will set the "-e" option and the parameters ["foo"], and
// Params("+e") will unset the "-e" option and leave the parameters untouched.
//
// This is similar to what the interpreter's "set" builtin does.
// See [BashOpts] for the Bash options which "set" cannot change.
func Params(args ...string) RunnerOption {
	return func(r *Runner) error {
		fp := flagParser{remaining: args, plus: true}
		for {
			if rest := fp.args(); fp.current == "" && len(rest) > 0 && (rest[0] == "-" || rest[0] == "+") {
				fp.remaining = rest[1:]
				if rest[0] == "+" {
					continue // like Bash, a lone plus is ignored
				}
				// Like Bash, a lone dash ends the options and turns off
				// the -x and -v options; note that we don't support -v.
				r.opts[optXTrace] = false
				if len(fp.remaining) == 0 {
					fp.remaining = nil // keep the current parameters
				}
				break
			}
			if !fp.more() {
				break
			}
			flag := fp.flag()
			enable := flag[0] == '-'
			if flag[1] != 'o' {
				opt := r.posixOptByFlag(flag[1])
				if opt == nil {
					return fmt.Errorf("Illegal option -%c", flag[1])
				}
				*opt = enable
				continue
			}
			value := fp.value()
			if value == "" && enable {
				r.printOptsDash()
				continue
			}
			if value == "" && !enable {
				for _, name := range dashOptOrder {
					setFlag := "+o"
					if *r.posixOptByName(name) {
						setFlag = "-o"
					}
					r.outf("set %s %s\n", setFlag, name)
				}
				continue
			}
			opt := r.posixOptByName(value)
			if opt == nil {
				return fmt.Errorf("Illegal option -o %s", value)
			}
			*opt = enable
		}
		if args := fp.args(); args != nil {
			// If "--" wasn't given and there were zero arguments,
			// we don't want to override the current parameters.
			r.Params = args
			// Like dash's setparam, new positional parameters restart the
			// getopts scan.
			r.optState = getopts{optind: 1, optoff: -1}

			// Record whether a sourced script sets the parameters.
			if r.inSource {
				r.sourceSetParams = true
			}
		}
		return nil
	}
}

// BashOpts sets or unsets Bash shell options. For example,
// BashOpts("-s", "extglob", "globstar") sets both the "extglob" and "globstar"
// options, and BashOpts("-u", "extglob") unsets "extglob" alone.
//
// Just like the builtin, "-o" restricts the names to the POSIX options,
// which [Params] can set as well.
//
// This is similar to what the interpreter's "shopt" builtin does, except that
// no arguments is a no-op rather than printing all options.
func BashOpts(args ...string) RunnerOption {
	return func(r *Runner) error {
		mode := ""
		posixOpts := false
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-s", "-u":
				mode = flag
			case "-o":
				posixOpts = true
			default:
				return fmt.Errorf("invalid option: %q", flag)
			}
		}
		names := fp.args()
		if len(names) > 0 && mode == "" {
			return fmt.Errorf("either -s or -u must be given to set or unset options")
		}
		for _, name := range names {
			opt, supported := (*bool)(nil), true
			if posixOpts {
				opt = r.posixOptByName(name)
			} else {
				opt, supported = r.bashOptByName(name)
			}
			if opt == nil {
				return fmt.Errorf("invalid option name: %q", name)
			}
			if !supported {
				return fmt.Errorf("unsupported option: %q", name)
			}
			*opt = mode == "-s"
		}
		if r.didReset {
			// Some options affect expansion; before the first reset,
			// the reset itself takes care of this.
			r.updateExpandOpts()
		}
		return nil
	}
}

// CallHandler sets the call handler. See [CallHandlerFunc] for more info.
func CallHandler(f CallHandlerFunc) RunnerOption {
	return func(r *Runner) error {
		r.callHandler = f
		return nil
	}
}

// ExecHandler sets one command execution handler,
// which replaces [DefaultExecHandler](2 * time.Second).
//
// Deprecated: use [ExecHandlers] instead, which allows chaining handlers more easily
// like middleware functions. To replace the default handler like this option does,
// use a middleware which returns f without calling "next".
func ExecHandler(f ExecHandlerFunc) RunnerOption {
	return func(r *Runner) error {
		r.execHandlerIsDefault = false
		r.execHandler = f
		return nil
	}
}

// ExecHandlers appends middlewares to handle command execution.
// The middlewares are chained from first to last, and the first is called by the runner.
// Each middleware is expected to call the "next" middleware at most once.
//
// For example, a middleware may implement only some commands.
// For those commands, it can run its logic and avoid calling "next".
// For any other commands, it can call "next" with the original parameters.
//
// Another common example is a middleware which always calls "next",
// but runs custom logic either before or after that call.
// For instance, a middleware could change the arguments to the "next" call,
// or it could print log lines before or after the call to "next".
//
// The last exec handler is always [DefaultExecHandler](2 * time.Second).
// It only runs if every middleware calls "next", so a middleware which
// never does replaces it, along with any middlewares after it.
func ExecHandlers(middlewares ...func(next ExecHandlerFunc) ExecHandlerFunc) RunnerOption {
	return func(r *Runner) error {
		r.execHandlerIsDefault = false
		r.execMiddlewares = append(r.execMiddlewares, middlewares...)
		return nil
	}
}

// TODO(v4): now that [ExecHandlers] allows calling a next handler with changed
// arguments, one of the two advantages of [CallHandler] is gone. The other is the
// ability to work with builtins; if we make [ExecHandlers] work with builtins, we
// could join both APIs. The handler must then be told what the command resolved to,
// and [HandlerContext.Builtin] can be removed.

// OpenHandler sets file open handler. See [OpenHandlerFunc] for more info.
func OpenHandler(f OpenHandlerFunc) RunnerOption {
	return func(r *Runner) error {
		r.openHandler = f
		return nil
	}
}

// OfflinePathError marks a PathError from the open handler as the caller's
// own message (an offline member, a lazy mount): a redirect prints it as
// given instead of wording it as dash words an OS open error.
func OfflinePathError(f func(*os.PathError) bool) RunnerOption {
	return func(r *Runner) error {
		r.offlineIsPathError = f
		return nil
	}
}

// ReadDirHandler sets the read directory handler. See [ReadDirHandlerFunc] for more info.
//
// Deprecated: use [ReadDirHandler2].
func ReadDirHandler(f ReadDirHandlerFunc) RunnerOption {
	return func(r *Runner) error {
		r.readDirHandler = func(ctx context.Context, path string) ([]fs.DirEntry, error) {
			// A custom handler may be arbitrarily slow, e.g. when globbing.
			HandlerCtx(ctx).runner.reportBgStart(0)
			infos, err := f(ctx, path)
			if err != nil {
				return nil, err
			}
			entries := make([]fs.DirEntry, len(infos))
			for i, info := range infos {
				entries[i] = fs.FileInfoToDirEntry(info)
			}
			return entries, nil
		}
		return nil
	}
}

// ReadDirHandler2 sets the read directory handler. See [ReadDirHandlerFunc2] for more info.
func ReadDirHandler2(f ReadDirHandlerFunc2) RunnerOption {
	return func(r *Runner) error {
		r.readDirHandler = func(ctx context.Context, path string) ([]fs.DirEntry, error) {
			// A custom handler may be arbitrarily slow, e.g. when globbing.
			HandlerCtx(ctx).runner.reportBgStart(0)
			return f(ctx, path)
		}
		return nil
	}
}

// StatHandler sets the stat handler. See [StatHandlerFunc] for more info.
func StatHandler(f StatHandlerFunc) RunnerOption {
	return func(r *Runner) error {
		r.statHandler = f
		return nil
	}
}

// AccessHandler sets the file access handler. See [AccessHandlerFunc] for more info.
func AccessHandler(f AccessHandlerFunc) RunnerOption {
	return func(r *Runner) error {
		r.accessHandler = f
		return nil
	}
}

// ProcSubstHandler sets the process substitution handler.
// See [ProcSubstHandlerFunc] for more info.
func ProcSubstHandler(f ProcSubstHandlerFunc) RunnerOption {
	return func(r *Runner) error {
		r.procSubstHandler = f
		return nil
	}
}

// StdIO configures an interpreter's standard input, standard output, and
// standard error. If out or err are nil, they default to a writer that discards
// the output.
//
// Note that providing a non-nil standard input other than [*os.File] will require
// an [os.Pipe] and spawning a goroutine to copy into it,
// as an [os.File] is the only way to share a reader with subprocesses.
// This may cause the interpreter to consume the entire reader.
// See [os/exec.Cmd.Stdin].
//
// When providing an [*os.File] as standard input, consider using an [os.Pipe]
// as it has the best chance to support cancellable reads via [os.File.SetReadDeadline],
// so that cancelling the runner's context can stop a blocked standard input read.
//
// On js/wasm, where there are no subprocesses nor OS pipes, any reader is used
// directly, and read deadlines are not supported: cancelling the runner's
// context cannot stop a blocked standard input read.
func StdIO(in io.Reader, out, err io.Writer) RunnerOption {
	return func(r *Runner) error {
		stdin, _err := newStdinFile(in)
		if _err != nil {
			return _err
		}
		r.stdin = stdin
		if out == nil {
			out = io.Discard
		}
		r.stdout = out
		if err == nil {
			err = io.Discard
		}
		r.stderr = err
		return nil
	}
}

func (r *Runner) posixOptByName(name string) *bool {
	for i, opt := range &posixOptsTable {
		if opt.name == name {
			return &r.opts[i]
		}
	}
	return nil
}

// SetMonitor is what `set -m` and `set -o monitor` do: dash turns job
// control off and warns when the shell has no terminal ("can't access tty;
// job control turned off"), and the option stays off; bssh has no job
// control, so it warns the same and accepts the option either way.
func (r *Runner) SetMonitor(enable bool) {
	if enable && !r.hasTTY {
		r.errf("set: can't access tty; job control turned off\n")
	}
	*r.posixOptByName("monitor") = false
}

// posixOptFlags returns the one-character flags of the enabled POSIX options,
// as held by the "$-" special parameter.
func (r *Runner) posixOptFlags() string {
	// Note that some options, such as pipefail, have no one-character flag.
	flags := make([]byte, 0, len(posixOptsTable))
	for i, opt := range &posixOptsTable {
		if opt.flag != ' ' && r.opts[i] {
			flags = append(flags, opt.flag)
		}
	}
	slices.Sort(flags) // posixOptsTable is sorted by name rather than by flag
	return string(flags)
}

func (r *Runner) posixOptByFlag(flag byte) *bool {
	for i, opt := range &posixOptsTable {
		if opt.flag == flag {
			return &r.opts[i]
		}
	}
	return nil
}

func (r *Runner) bashOptByName(name string) (status *bool, supported bool) {
	for i, opt := range bashOptsTable {
		if opt.name == name {
			index := len(posixOptsTable) + i
			return &r.opts[index], opt.supported
		}
	}
	return nil, false
}

// runnerOpts contains all POSIX Shell and Bash options as one contiguous table.
type runnerOpts [len(posixOptsTable) + len(bashOptsTable)]bool

type posixOpt struct {
	flag byte   // one-character flag form for this option; a space if none exists
	name string // full name of the option
}

type bashOpt struct {
	name         string
	defaultState bool // Bash's default value for this option
	supported    bool // whether we support the option's non-default state
}

var posixOptsTable = [...]posixOpt{
	// The entries with a flag come first, so that "$-" and posixOptFlags
	// only see real flags. The dash names bssh accepts but does nothing
	// with (monitor, vi, emacs, notify, privileged, nolog, stdin,
	// ignoreeof, interactive, debug) have no flag: they only have to set
	// and clear.
	{'a', "allexport"},
	{'b', "notify"},
	{'e', "errexit"},
	{'C', "noclobber"},
	{'n', "noexec"},
	{'f', "noglob"},
	{'m', "monitor"},
	{'p', "privileged"},
	{'u', "nounset"},
	{'v', "verbose"},
	{'x', "xtrace"},
	{' ', "emacs"},
	{' ', "vi"},
	{' ', "nolog"},
	{' ', "stdin"},
	{' ', "ignoreeof"},
	{' ', "interactive"},
	{' ', "debug"},
}

// dashOptOrder is the order dash lists `set -o` in, which is neither the
// order of posixOptsTable nor alphabetical.
var dashOptOrder = [...]string{
	"errexit", "noglob", "ignoreeof", "interactive", "monitor", "noexec",
	"stdin", "xtrace", "verbose", "vi", "emacs", "noclobber", "allexport",
	"notify", "nounset", "privileged", "nolog", "debug",
}

var bashOptsTable = [...]bashOpt{
	// supported options, sorted alphabetically by name
	{
		name:         "dotglob",
		defaultState: false,
		supported:    true,
	},
	{
		name:         "expand_aliases",
		defaultState: false,
		supported:    true,
	},
	{
		name:         "extglob",
		defaultState: false,
		supported:    true,
	},
	{
		name:         "globstar",
		defaultState: false,
		supported:    true,
	},
	{
		name:         "lastpipe",
		defaultState: false,
		supported:    true,
	},
	{
		name:         "nocaseglob",
		defaultState: false,
		supported:    true,
	},
	{
		name:         "nullglob",
		defaultState: false,
		supported:    true,
	},
	// unsupported options, sorted alphabetically by name
	{name: "assoc_expand_once"},
	{name: "autocd"},
	{name: "cdable_vars"},
	{name: "cdspell"},
	{name: "checkhash"},
	{name: "checkjobs"},
	{
		name:         "checkwinsize",
		defaultState: true,
	},
	{
		name:         "cmdhist",
		defaultState: true,
	},
	{name: "compat31"},
	{name: "compat32"},
	{name: "compat40"},
	{name: "compat41"},
	{name: "compat42"},
	{name: "compat43"},
	{name: "compat44"},
	{
		name:         "complete_fullquote",
		defaultState: true,
	},
	{name: "direxpand"},
	{name: "dirspell"},
	{name: "execfail"},
	{name: "extdebug"},
	{
		name:         "extquote",
		defaultState: true,
	},
	{name: "failglob"},
	{
		name:         "force_fignore",
		defaultState: true,
	},
	{name: "globasciiranges"},
	{name: "gnu_errfmt"},
	{name: "histappend"},
	{name: "histreedit"},
	{name: "histverify"},
	{
		name:         "hostcomplete",
		defaultState: true,
	},
	{name: "huponexit"},
	{
		name:         "inherit_errexit",
		defaultState: true,
	},
	{
		name:         "interactive_comments",
		defaultState: true,
	},
	{name: "lithist"},
	{name: "localvar_inherit"},
	{name: "localvar_unset"},
	{name: "login_shell"},
	{name: "mailwarn"},
	{name: "no_empty_cmd_completion"},
	{name: "nocasematch"},
	{
		name:         "progcomp",
		defaultState: true,
	},
	{name: "progcomp_alias"},
	{
		name:         "promptvars",
		defaultState: true,
	},
	{name: "restricted_shell"},
	{name: "shift_verbose"},
	{
		name:         "sourcepath",
		defaultState: true,
	},
	{name: "xpg_echo"},
}

// To access the shell options arrays without a linear search when we
// know which option we're after at compile time. First come the shell options,
// then the bash options.
const (
	// These correspond to indexes in [posixOptsTable], in its order
	optAllExport = iota
	optNotify
	optErrExit
	optNoClobber
	optNoExec
	optNoGlob
	optMonitor
	optPrivileged
	optNoUnset
	optVerbose
	optXTrace
	optEmacs
	optVi
	optNolog
	optStdin
	optIgnoreEOF
	optInteractive
	optDebug

	// These correspond to indexes (offset by the above items) of
	// supported options in [bashOptsTable]. Every posix option above must
	// be listed here, or these shift and alias expansion reads vi's slot.
	optDotGlob
	optExpandAliases
	optExtGlob
	optGlobStar
	optLastPipe
	optNoCaseGlob
	optNullGlob
)

// The bash option constants must start right after the posix ones: a
// missing entry above shifts them all, and this fails to compile instead.
const _ = uint(optDotGlob - len(posixOptsTable))

// Reset returns a runner to its initial state, right before the first call to
// Run or Reset.
//
// Typically, this function only needs to be called if a runner is reused to run
// multiple programs non-incrementally. Not calling Reset between each run will
// mean that the shell state will be kept, including variables, options, and the
// current directory.
//
// Background jobs keep running, like those of a shell which exited, but they
// are no longer known to builtins such as jobs or kill. To stop or join them,
// cancel the context given to [Runner.Run], or the one given to
// [BackgroundContext], and call [Runner.WaitBackground].
func (r *Runner) Reset() {
	if !r.usedNew {
		panic("use interp.New to construct a Runner")
	}
	r.closeKeptFiles()
	if !r.didReset {
		r.origDir = r.Dir
		r.origParams = r.Params
		r.origOpts = r.opts
		r.origScriptMode = r.scriptMode
		r.origStdin = r.stdin
		r.origStdout = r.stdout
		r.origStderr = r.stderr

		if r.execHandler != nil && len(r.execMiddlewares) > 0 {
			panic("interp.ExecHandler should be replaced with interp.ExecHandlers, not mixed")
		}
		if r.execHandler == nil {
			r.execHandler = DefaultExecHandler(2 * time.Second)
		}
		// Middlewares are chained from first to last, and each can call the
		// next in the chain, so we need to construct the chain backwards.
		for _, mw := range slices.Backward(r.execMiddlewares) {
			r.execHandler = mw(r.execHandler)
		}
		// Fill tempDir; only need to do this once given that Env will not change.
		if dir := r.Env.Get("TMPDIR").String(); filepath.IsAbs(dir) {
			r.tempDir = dir
		} else {
			r.tempDir = os.TempDir()
		}
		// Clean it as we will later do a string prefix match.
		r.tempDir = filepath.Clean(r.tempDir)
	}
	// reset the internal state
	if r.cmdPaths == nil {
		r.cmdPaths = make(map[string]string)
	}
	*r = Runner{
		Env:                  r.Env,
		tempDir:              r.tempDir,
		umask:                processUmask(r.umaskOnce),
		umaskOnce:            r.umaskOnce,
		callHandler:          r.callHandler,
		execHandler:          r.execHandler,
		execHandlerIsDefault: r.execHandlerIsDefault,
		cmdPaths:             r.cmdPaths,
		openHandler:          r.openHandler,
		readDirHandler:       r.readDirHandler,
		statHandler:          r.statHandler,
		accessHandler:        r.accessHandler,
		procSubstHandler:     r.procSubstHandler,
		procSubsts:           r.procSubsts,
		bgJobs:               r.bgJobs,
		shellSignal:          r.shellSignal,
		pendingSignal:        r.pendingSignal,
		jobsCtx:              r.jobsCtx,
		holds:                r.holds, // only set mid-statement, for a nested shell
		source:               r.source,
		history:              r.history,

		// These can be set by functions like [Dir] or [Params], but
		// builtins can overwrite them; reset the fields to whatever the
		// constructor set up.
		Dir:    r.origDir,
		Params: r.origParams,
		opts:   r.origOpts,
		// A caller sets incremental before the first Run, which resets
		// the shell state: it describes how the program is run, not
		// state a program's commands change.
		incremental: r.incremental,
		scriptMode:  r.origScriptMode,
		stdin:       r.origStdin,
		stdout:      r.origStdout,
		stderr:      r.origStderr,

		origDir:        r.origDir,
		origParams:     r.origParams,
		origOpts:       r.origOpts,
		origScriptMode: r.origScriptMode,
		origStdin:      r.origStdin,
		origStdout:     r.origStdout,
		origStderr:     r.origStderr,

		// emptied below, to reuse the space
		Vars: r.Vars,

		dirStack: r.dirStack[:0],
		usedNew:  r.usedNew,
	}
	// Ensure we stop referencing any pointers before we reuse bgProcs.
	clear(r.bgProcs)
	r.bgProcs = r.bgProcs[:0]

	if r.Vars == nil {
		r.Vars = make(map[string]expand.Variable)
	} else {
		clear(r.Vars)
	}
	// TODO(v4): let the caller supply the environment which the shell writes
	// its global variables to, much like `source`, rather than always keeping
	// them in an overlay. This requires redesigning how variables are stored
	// and modified, as [expand.WriteEnviron.Set] is currently too overloaded
	// for anyone but us to implement correctly.
	r.writeEnv = &overlayEnviron{parent: r.Env}
	if !r.writeEnv.Get("HOME").IsSet() {
		home, _ := os.UserHomeDir()
		r.setVarString("HOME", home)
	}
	for _, id := range []struct {
		name string
		fn   func() int
	}{
		{"UID", os.Getuid},
		{"EUID", os.Geteuid},
		{"GID", os.Getgid},
	} {
		if !r.writeEnv.Get(id.name).IsSet() {
			r.setVar(id.name, expand.Variable{
				Set:      true,
				Kind:     expand.String,
				ReadOnly: true,
				Str:      strconv.Itoa(id.fn()),
			})
		}
	}
	// Like Bash, always export PWD.
	r.setVar("PWD", expand.Variable{Set: true, Exported: true, Kind: expand.String, Str: r.Dir})
	r.setVarString("IFS", " \t\n")
	r.setVarString("OPTIND", "1")

	r.dirStack = append(r.dirStack, r.Dir)

	r.didReset = true
}

// TODO(v4): replace ExitStatus with [ExitError]; see doc/plan-v4.md.

// ExitStatus is a non-zero status code resulting from running a shell node.
type ExitStatus uint8

func (s ExitStatus) Error() string { return fmt.Sprintf("exit status %d", s) }

// ExitError is an error which exits the entire shell when returned by an
// [ExecHandlerFunc], rather than only failing the command at hand.
// Use [Exit] or [Fatal] to create one.
type ExitError struct {
	status uint8
	fatal  bool
	err    error // the cause of a fatal exit, if any
}

// Exit returns an error which, when returned by an [ExecHandlerFunc],
// exits the shell with the given status like the exit builtin,
// which takes the status modulo 256.
// Exit traps run as usual, and [Runner.Run] returns an [ExitStatus]
// if the status is non-zero, or nil otherwise.
// Inside a subshell or command substitution, only that subshell exits.
func Exit(status int) error {
	return &ExitError{status: uint8(status)}
}

// Fatal returns an error which, when returned by an [ExecHandlerFunc],
// halts the shell like any other error would, but with the given exit status.
// Exit traps run as usual, and [Runner.Run] returns the error,
// which wraps err and an [ExitStatus]. The status is taken modulo 256
// like the exit builtin, and a resulting zero is treated as 1,
// as a fatal exit cannot succeed. err may be nil.
func Fatal(status int, err error) error {
	code := uint8(status)
	if code == 0 {
		code = 1
	}
	return &ExitError{status: code, fatal: true, err: err}
}

// Status returns the exit status which the shell exits with, from 0 to 255.
func (e *ExitError) Status() int { return int(e.status) }

func (e *ExitError) Error() string {
	if e.err != nil {
		return e.err.Error()
	}
	return ExitStatus(e.status).Error()
}

// Unwrap returns the cause given to [Fatal], if any,
// followed by the [ExitStatus] if it is non-zero.
func (e *ExitError) Unwrap() []error {
	var errs []error
	if e.err != nil {
		errs = append(errs, e.err)
	}
	if e.status != 0 {
		errs = append(errs, ExitStatus(e.status))
	}
	return errs
}

// NewExitStatus creates an error which contains the specified exit status code.
//
// Deprecated: use [ExitStatus] directly.
//
//go:fix inline
func NewExitStatus(status uint8) error {
	return ExitStatus(status)
}

// IsExitStatus checks whether error contains an exit status and returns it.
//
// Deprecated: use [errors.As] with [ExitStatus] directly.
//
//go:fix inline
func IsExitStatus(err error) (status uint8, ok bool) {
	if es, ok := errors.AsType[ExitStatus](err); ok {
		return uint8(es), true
	}
	return 0, false
}

// Run interprets a node, which can be a [*File], [*Stmt], or [Command]. If a non-nil
// error is returned, it will typically contain a command's exit status, which
// can be retrieved with [IsExitStatus].
//
// Run can be called multiple times synchronously to interpret programs
// incrementally. To reuse a [Runner] without keeping the internal shell state,
// call Reset.
//
// Calling Run on an entire [*File] implies an exit, meaning that an exit trap may
// run.
//
// Run does not wait for background shells or process substitutions, which may
// keep running after it returns, writing output and holding the files they
// inherited open; see [Runner.WaitBackground].
func (r *Runner) Run(ctx context.Context, node syntax.Node) error {
	if !r.didReset {
		r.Reset()
	}
	if r.pendingSignal != nil {
		// A signal delivered to the process may end the command running
		// (an untrapped TERM, say): the handler cancels this context, and
		// the command, started with it, is ended as sh ends it. A
		// trapped signal only runs its trap at the boundary, so it
		// cancels nothing.
		var cancel context.CancelCauseFunc
		ctx, cancel = context.WithCancelCause(ctx)
		defer cancel(nil)
		r.shellSignal.cancelRun.Store(&cancel)
	}
	r.fillExpandConfig(ctx)
	// A child that finished during the previous Run is reported now, while
	// its status is still $?: zeroing the exit first made a CHLD trap run
	// across lines see c-0 where sh sees the child's status.
	r.pollChld(ctx)
	r.exit = exitStatus{}
	r.filename = ""
	r.bindShellSignal()
	switch node := node.(type) {
	case *syntax.File:
		r.filename = node.Name
		r.scriptStmts(ctx, node.Stmts)
		r.takeShellSignal(ctx)
	case *syntax.Stmt:
		r.stmt(ctx, node)
		r.endDiscard()
	case syntax.Command:
		n := len(r.holds)
		r.cmd(ctx, node)
		r.releaseHolds(n) // a bare Command bypasses stmt
		r.endDiscard()
	default:
		return fmt.Errorf("node can only be File, Stmt, or Command: %T", node)
	}
	// A bare Command bypasses stmt, which normally updates lastExit.
	r.lastExit = r.exit
	// Running an entire file implies an exit; a statement or command
	// only exits the shell via the exit builtin, errexit, and so on.
	// A program run in pieces is not over with one piece: the caller
	// ends it with [Runner.EndProgram], which runs the EXIT trap.
	_, isFile := node.(*syntax.File)
	if (isFile && !r.incremental) || r.exit.exiting {
		r.pollChld(ctx)
		r.exit.shellExiting = true
		r.trapCallback(ctx, r.callbackExit, "exit")
	}
	maps.Insert(r.Vars, r.writeEnv.Each)
	// Return the first of: a fatal error, a non-fatal handler error, or the exit code.
	if err := r.exit.err; err != nil {
		if r.exit.code == 0 {
			// This should never happen; too much code relies on checking [exitStatus.code]
			// to see if the last command succeeded or failed. [exitStatus.err] should only be
			// additional information, so fail loudly if the invariant is broken.
			panic("ended up with a non-nil exitStatus.err but a zero exitStatus.code")
		}
		return err
	}
	if code := r.exit.code; code != 0 {
		return ExitStatus(code)
	}
	return nil
}

// Incremental says the program is run in pieces, one statement sequence at a
// time (see [Runner.Run]): the EXIT trap and the files kept by exec run at the
// program's end, not at the end of each piece, as sh keeps them for a script it
// reads line by line. The caller ends the program with [Runner.EndProgram].
func (r *Runner) Incremental(enabled bool) {
	r.incremental = enabled
}

// EndProgram ends a program run in pieces: it sets the shell's status to
// code, as the last line left it, runs the EXIT trap if one is set, and
// closes the files kept by exec. The trap may exit with a status of its own;
// it returns the shell's status as Run does.
func (r *Runner) EndProgram(ctx context.Context, code uint8) error {
	// An `exit` already ran the EXIT trap in Run: sh runs it once.
	exited := r.exit.exiting
	if !exited {
		r.exit = exitStatus{code: code}
		r.lastExit = r.exit
		r.pollChld(ctx)
		r.exit.shellExiting = true
		r.trapCallback(ctx, r.callbackExit, "exit")
	}
	r.closeKeptFiles()
	r.stdin, r.stdout, r.stderr = r.origStdin, r.origStdout, r.origStderr
	if err := r.exit.err; err != nil {
		return err
	}
	if c := r.exit.code; c != 0 {
		return ExitStatus(c)
	}
	return nil
}

// Exited reports whether the last Run call should exit an entire shell. This
// can be triggered by the "exit" built-in command, for example.
//
// Note that this state is overwritten at every Run call, so it should be
// checked immediately after each Run call.
func (r *Runner) Exited() bool {
	return r.exit.exiting
}

// unshareFuncs copies Funcs if they are shared with a parent shell.
func (r *Runner) unshareFuncs() {
	if r.sharedFuncs {
		r.Funcs = maps.Clone(r.Funcs)
		r.funcUnit = maps.Clone(r.funcUnit)
		r.sharedFuncs = false
	}
}

// unshareAlias copies alias if it is shared with a parent shell.
func (r *Runner) unshareAlias() {
	if r.sharedAlias {
		r.alias = maps.Clone(r.alias)
		r.sharedAlias = false
	}
}

// WaitBackground waits for all background shells and process substitutions
// started by this runner or its subshells. Unlike the wait builtin, it covers
// jobs started by subshells such as `(cmd &)`, and it does not affect the exit
// status. It does not cover processes left behind by external programs,
// nor the jobs of copies made via [Runner.Subshell].
//
// Call it after [Runner.Run] returns. To stop the jobs rather than wait for
// them to finish, cancel the context given to Run first, or the one given to
// [BackgroundContext] if set.
func (r *Runner) WaitBackground() {
	r.bgJobs.Wait()
}

// Subshell makes a copy of the given [Runner], suitable for use concurrently
// with the original. The copy will have the same environment, including
// variables and functions, but they can all be modified without affecting the
// original. Resetting the copy via [Runner.Reset] returns it to the same
// initial state that resetting the original would.
//
// Subshell is not safe to use concurrently with [Run]. Orchestrating this is
// left up to the caller; no locking is performed.
//
// To replace e.g. stdin/out/err, do [StdIO](r.stdin, r.stdout, r.stderr)(r) on
// the copy.
func (r *Runner) Subshell() *Runner {
	r2 := r.subshell(true)
	r2.bgJobs = new(sync.WaitGroup)
	r2.holds = nil // no statement is in progress, and a copy never releases
	return r2
}

// subshell is like [Runner.Subshell], but allows skipping some allocations and copies
// when creating subshells which will not be used concurrently with the parent shell.
// A subshell which may outlive the current statement must use [Runner.bgSubshell].
// TODO(v4): rename Subshell to Clone, making its deep copy explicit and
// leaving room for exposing this cheaper variant under a name of its own,
// if a use case for it ever appears.
func (r *Runner) subshell(background bool) *Runner {
	if !r.didReset {
		r.Reset()
	}
	// Keep in sync with the Runner type. Manually copy fields, to not copy
	// sensitive ones like [errgroup.Group], and to do deep copies of slices.
	r2 := &Runner{
		Env:                  r.Env,
		Dir:                  r.Dir,
		tempDir:              r.tempDir,
		umask:                r.umask,
		umaskOnce:            r.umaskOnce,
		inSubshell:           true,
		Params:               r.Params,
		callHandler:          r.callHandler,
		execHandler:          r.execHandler,
		execHandlerIsDefault: r.execHandlerIsDefault,
		cmdPaths:             maps.Clone(r.cmdPaths),
		openHandler:          r.openHandler,
		readDirHandler:       r.readDirHandler,
		statHandler:          r.statHandler,
		accessHandler:        r.accessHandler,
		procSubstHandler:     r.procSubstHandler,
		procSubsts:           r.procSubsts,
		bgJobs:               r.bgJobs,
		shellSignal:          r.shellSignal,
		jobsCtx:              r.jobsCtx,
		stdin:                r.stdin,
		stdout:               r.stdout,
		stderr:               r.stderr,
		filename:             r.filename,
		source:               r.source,
		inFunc:               r.inFunc,
		inSource:             r.inSource,
		opts:                 r.opts,
		noErrExit:            r.noErrExit,
		scriptMode:           r.scriptMode,
		fdTable:              maps.Clone(r.fdTable),
		usedNew:              r.usedNew,
		exit:                 r.exit,
		lastExit:             r.lastExit,
		callDepth:            r.callDepth,
		evalDepth:            r.evalDepth,
		stmtDepth:            r.stmtDepth,
		holds:                r.inheritedHolds(),
		cmdSubst:             r.cmdSubst,
		// An alias's parse unit is numbered by the whole shell: a
		// subshell runs text already parsed by its parent, so it shares
		// the counters and the function body units.
		aliasSeq:   r.aliasSeq,
		aliasParse: r.aliasParse,
		aliasExec:  r.aliasExec,
		funcUnit:   r.funcUnit,

		// Used by Reset, by Run after redirections by the exec builtin,
		// and by process substitutions.
		origDir:        r.origDir,
		origParams:     r.origParams,
		origOpts:       r.origOpts,
		origScriptMode: r.origScriptMode,
		origStdin:      r.origStdin,
		origStdout:     r.origStdout,
		origStderr:     r.origStderr,
	}
	// Variables, funcs, and aliases might be modified. A subshell which
	// does not run alongside the parent shell only copies them once it
	// first modifies them.
	r2.Funcs, r2.alias = r.Funcs, r.alias
	r2.sharedFuncs, r2.sharedAlias = true, true
	if background {
		r2.writeEnv = r.writeEnv.clone()
		r2.unshareFuncs()
		r2.unshareAlias()
	} else {
		r2.writeEnv = r.writeEnv.share()
	}
	r2.disabledBuiltins = maps.Clone(r.disabledBuiltins)
	// A subshell's history is its own copy: `(history -c)` leaves the
	// parent's list alone, as in bash.
	r2.history = r.history.clone()
	r2.Vars = make(map[string]expand.Variable)

	r2.dirStack = append(r2.dirBootstrap[:0], r.dirStack...)
	r2.fillExpandConfig(r.ectx)
	// The process mask is shared with the parent; remember what it was so
	// exitSubshell can put it back after a `umask` in this subshell. A
	// background subshell may outlive the parent's next umask, so it does
	// not put one back.
	if !background {
		saved := processUmask(r.umaskOnce)
		r2.umaskSaved = &saved
	}
	r2.didReset = true
	return r2
}
