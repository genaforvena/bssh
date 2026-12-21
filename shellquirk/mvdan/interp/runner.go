// Copyright (c) 2017, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

package interp

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"maps"
	"math"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/internal"
	"mvdan.cc/sh/v3/pattern"
	"mvdan.cc/sh/v3/syntax"
)

const (
	// shellReplyPS3Var, or PS3, is a special variable in Bash used by the select command,
	// while the shell is awaiting for input. the default value is [shellDefaultPS3]
	shellReplyPS3Var = "PS3"
	// shellDefaultPS3, or #?, is PS3's default value
	shellDefaultPS3 = "#? "
	// shellReplyVar, or REPLY, is a special variable in Bash that is used to store the result of
	// the select command or of the read command, when no variable name is specified
	shellReplyVar = "REPLY"
)

// cmdSubstWriter collects the output of a command substitution, which may
// be written concurrently or after it is done, such as by background jobs.
// Once a write fails, such as over the limits in [expand], every runner
// within it stops; see [Runner.stop].
type cmdSubstWriter struct {
	parent *cmdSubstWriter // the enclosing command substitution, if any
	failed atomic.Bool

	mu sync.Mutex
	w  io.Writer // [io.Discard] once the substitution is done
}

func (cw *cmdSubstWriter) Write(p []byte) (int, error) {
	return cw.write(func(w io.Writer) (int, error) { return w.Write(p) })
}

// WriteString avoids copying s, as builtins like echo write strings.
func (cw *cmdSubstWriter) WriteString(s string) (int, error) {
	return cw.write(func(w io.Writer) (int, error) { return io.WriteString(w, s) })
}

func (cw *cmdSubstWriter) write(fn func(io.Writer) (int, error)) (int, error) {
	cw.mu.Lock()
	defer cw.mu.Unlock()
	n, err := fn(cw.w)
	if err != nil {
		cw.failed.Store(true)
	}
	return n, err
}

func (r *Runner) fillExpandConfig(ctx context.Context) {
	r.ectx = ctx
	r.ecfg = &expand.Config{
		Source: r.source,
		Env:    expandEnv{r},
		CmdSubst: func(w io.Writer, cs *syntax.CmdSubst) error {
			r.reportBgStart(0) // runs arbitrary shell code
			if nw, ok := w.(internal.NestingWriter); ok {
				// The expansion's nesting is on the Go stack too,
				// including for the expansion of a $(<file) path.
				nesting := nw.Nesting()
				r.stmtDepth += nesting
				defer func() { r.stmtDepth -= nesting }()
			}
			switch len(cs.Stmts) {
			case 0: // nothing to do
				return nil
			case 1: // $(<file)
				word := catShortcutArg(cs.Stmts[0])
				if word == nil {
					break
				}
				path := r.literal(word)
				f, err := r.open(ctx, path, os.O_RDONLY, 0, true)
				if err != nil {
					// The message is already worded by open; dash's
					// failed redirect leaves the substitution's status
					// at 2, which an assignment takes as its own (and
					// errexit acts on). Returning the error would print
					// it a second time, in Go's wording.
					r.lastExpandExit = exitStatus{code: 2}
					return nil
				}
				_, err = io.Copy(w, f)
				f.Close()
				return err
			}
			r2 := r.subshell(false)
			cw := &cmdSubstWriter{parent: r.cmdSubst, w: w}
			r2.stdout, r2.cmdSubst = cw, cw
			r2.stmts(ctx, cs.Stmts)
			r2.exitSubshell(ctx)
			cw.mu.Lock()
			cw.w = io.Discard // w may be reused once we return
			cw.mu.Unlock()
			r.lastExpandExit = r2.exit
			if r2.exit.fatalExit {
				return r2.exit.err // surface fatal errors immediately
			}
			return nil
		},
		ProcSubst: func(ps *syntax.ProcSubst) (string, error) {
			if ps.Op == syntax.CmdInTemp { // zsh's =(...)
				return "", fmt.Errorf("unsupported")
			}
			if len(ps.Stmts) == 0 { // nothing to do
				return os.DevNull, nil
			}

			psf, err := r.procSubstHandler(r.handlerCtx(ctx, handlerKindProcSubst, ps.OpPos), ps.Op)
			if err != nil {
				return "", err
			}
			r.procSubsts.add(psf)

			r2 := r.bgSubshell()
			// Nothing may ever open the process substitution,
			// so it is only waited on while it may still be used.
			openCtx, cancel := context.WithCancel(ctx)
			r.hold(cancelCloser(cancel), nil)
			stdout := r.origStdout
			// TODO: note that `man bash` mentions that `wait` only waits for the last
			// process substitution as long as it is $!; the logic here would mean we wait for all of them.
			bg := r.newBgProc()
			bg.procSubst = true
			r.bgProcs = append(r.bgProcs, bg)
			r.bgJobs.Go(func() {
				defer func() {
					*bg.exit = r2.exit
					close(bg.done)
				}()
				defer r2.releaseHolds(0)
				defer func() {
					r.procSubsts.remove(psf)
					if psf.Cleanup == nil {
						return
					}
					if err := psf.Cleanup(); err != nil {
						r.errf("cleaning up process substitution: %v\n", err)
					}
				}()
				f, err := psf.OpenSubshell(openCtx)
				if err != nil {
					r.errf("cannot open process substitution: %v\n", err)
					return
				}
				defer func() {
					if err := f.Close(); err != nil {
						r.errf("closing process substitution: %v\n", err)
					}
				}()
				switch ps.Op {
				case syntax.CmdIn:
					r2.stdout = f
				case syntax.CmdOut:
					stdin, err := newStdinFile(f)
					if err != nil {
						r.errf("cannot use process substitution as stdin: %v\n", err)
						return
					}
					r2.stdin = stdin
					r2.stdout = stdout
				default:
					// Should only happen if we forgot a case above.
					panic(fmt.Sprintf("unexpected process substitution operator: %q", ps.Op))
				}
				r2.dropUnusedHolds(len(r2.holds))
				r2.stmts(ctx, ps.Stmts)
				r2.exitSubshell(ctx)
			})
			return psf.Path, nil
		},
	}
	r.updateExpandOpts()
}

// catShortcutArg checks if a statement is of the form "$(<file)". The redirect
// word is returned if there's a match, and nil otherwise.
func catShortcutArg(stmt *syntax.Stmt) *syntax.Word {
	if stmt.Cmd != nil || stmt.Negated || stmt.Background || stmt.Coprocess || stmt.Disown {
		return nil
	}
	if len(stmt.Redirs) != 1 {
		return nil
	}
	redir := stmt.Redirs[0]
	if redir.Op != syntax.RdrIn {
		return nil
	}
	return redir.Word
}

func (r *Runner) updateExpandOpts() {
	if r.opts[optNoGlob] {
		r.ecfg.ReadDir2 = nil
	} else {
		r.ecfg.ReadDir2 = func(s string) ([]fs.DirEntry, error) {
			return r.readDirHandler(r.handlerCtx(r.ectx, handlerKindReadDir, todoPos), s)
		}
	}
	r.ecfg.GlobStar = r.opts[optGlobStar]
	r.ecfg.DotGlob = r.opts[optDotGlob]
	r.ecfg.NoCaseGlob = r.opts[optNoCaseGlob]
	r.ecfg.NullGlob = r.opts[optNullGlob]
	r.ecfg.NoUnset = r.opts[optNoUnset]
	r.ecfg.ExtGlob = r.opts[optExtGlob]
}

func (r *Runner) expandErr(err error) {
	if err == nil {
		return
	}
	_, unsetParam := errors.AsType[expand.UnsetParameterError](err)
	_, arithmExpr := errors.AsType[internal.ArithmExpressionError](err)
	_, badSubst := errors.AsType[internal.BadSubstitutionError](err)
	if (unsetParam || arithmExpr || badSubst) && r.curLine > 0 {
		// dash names the script and line for an unset parameter, a bad
		// substitution or an arithmetic error, as it does for a builtin
		// error ("dash: 1: arithmetic expression: division by zero: "1/0"").
		fmt.Fprintf(r.stderr, "%s: %d: %v\n", r.shellName(), r.curLine, err)
	} else {
		fmt.Fprintln(r.stderr, err)
	}
	_, fatal := errors.AsType[internal.FatalError](err)
	switch {
	case unsetParam, arithmExpr, badSubst:
		// Like dash, ${x?}, nounset, a bad substitution and a failed
		// arithmetic expansion exit a non-interactive shell with status 2.
		r.exit.code = 2
		r.exit.exiting = true
	case fatal, errors.Is(err, errReadOnly):
		// Others abandon the current commands, including an expansion
		// which assigns to a read-only variable, like ${i=3} or $((i=3)).
		// A read-only variable is dash's fatal error in a script: status 2.
		r.exit.discard()
		if errors.Is(err, errReadOnly) {
			r.exit.code = 2
		}
	}
}

// arithm evaluates an arithmetic expression, reporting any error, which is
// returned too.
func (r *Runner) arithm(expr syntax.ArithmExpr) (int, error) {
	n, err := expand.Arithm(r.ecfg, expr)
	_, expandErr := errors.AsType[internal.ArithmExpandError](err)
	_, fatal := errors.AsType[internal.FatalError](err)
	if expandErr || fatal {
		// Expanding a word like ${x:?msg} fails like in any expansion,
		// as does an error in a subscript like a[1/0].
		r.expandErr(err)
	} else if err != nil {
		// Unlike an expansion, the arithmetic command ((i=3)) and let
		// fail without exiting the shell when evaluating the expression.
		r.errf("%v\n", err)
		r.exit.code = 1
	}
	return n, err
}

// PartialNameError walks the part of an arithmetic expression a failed parse
// returned, in dash's evaluation order, against this shell's live variables:
// dash parses and evaluates in one descent, so what it read before the error
// is already evaluated, and a non-number is fatal (`Illegal number`). end is
// the offset the parser stopped at. It is for a caller wording a parse
// error, which has only the partial tree.
func (r *Runner) PartialNameError(expr syntax.ArithmExpr, end int) error {
	if expr == nil {
		return nil
	}
	// A Runner used before its first Reset has no writeEnv yet; its Env is
	// then all there is.
	var env expand.Environ = r.Env
	if r.writeEnv != nil {
		env = expandEnv{r}
	}
	cfg := expand.Config{Env: env}
	return expand.PartialNameError(&cfg, expr, end)
}

// subscript evaluates the subscript of an indexed array element, like i+1
// in a[i+1]=x. Like in Bash, an error doing so abandons the current commands.
func (r *Runner) subscript(expr syntax.ArithmExpr) (int, error) {
	n, err := expand.Arithm(r.ecfg, expr)
	err = internal.Fatal(err)
	r.expandErr(err)
	return n, err
}

func (r *Runner) fields(words ...*syntax.Word) []string {
	strs, err := expand.Fields(r.ecfg, words...)
	r.expandErr(err)
	return strs
}

func (r *Runner) literal(word *syntax.Word) string {
	str, err := expand.Literal(r.ecfg, word)
	r.expandErr(err)
	return str
}

func (r *Runner) assignWord(word *syntax.Word) string {
	str, err := expand.AssignValue(r.ecfg, word)
	r.expandErr(err)
	return str
}

func (r *Runner) document(word *syntax.Word) string {
	str, err := expand.Document(r.ecfg, word)
	r.expandErr(err)
	return str
}

func (r *Runner) pattern(word *syntax.Word) string {
	str, err := expand.Pattern(r.ecfg, word)
	r.expandErr(err)
	return str
}

// expandEnviron exposes [Runner]'s variables to the expand package.
type expandEnv struct {
	r *Runner
}

var _ expand.WriteEnviron = expandEnv{}

func (e expandEnv) Get(name string) expand.Variable {
	return e.r.lookupVar(name)
}

func (e expandEnv) Set(name string, vr expand.Variable) error {
	return e.r.setVarIn(name, vr, declPlain)
}

func (e expandEnv) Each(fn func(name string, vr expand.Variable) bool) {
	e.r.writeEnv.Each(fn)
}

var _ expand.WriteEnviron = (*overlayEnviron)(nil)

var todoPos syntax.Pos // for handlerCtx callers where we don't yet have a position

// errRedirReported is returned by redir once it has printed the message
// itself, so the statement does not print it a second time: the statement
// still fails with status 2, as dash fails it.
var errRedirReported = errors.New("redirection failed")

func (r *Runner) handlerCtx(ctx context.Context, kind handlerKind, pos syntax.Pos) context.Context {
	hc := HandlerContext{
		runner:         r,
		kind:           kind,
		Env:            &overlayEnviron{parent: r.writeEnv},
		Dir:            r.Dir,
		Pos:            pos,
		Stdout:         r.stdout,
		Stderr:         r.stderr,
		LastExitStatus: int(r.lastExit.code),
	}
	if r.stdin != nil { // do not leave hc.Stdin as a typed nil
		hc.Stdin = r.stdin
	}
	return context.WithValue(ctx, handlerCtxKey{}, hc)
}

func (r *Runner) out(s string) {
	r.writeOut(func(w io.Writer) { io.WriteString(w, s) })
}

func (r *Runner) outf(format string, a ...any) {
	r.writeOut(func(w io.Writer) { fmt.Fprintf(w, format, a...) })
}

// writeOut runs fn against r.stdout, remembering the first write error so a
// builtin can report it: a full disk (/dev/full) or a closed descriptor
// accepts the open and fails the write, and dash then prints
// "NAME: I/O error" and exits 1.
func (r *Runner) writeOut(fn func(io.Writer)) {
	werr := &writeErrWriter{w: r.stdout}
	fn(werr)
	if werr.err == nil || r.outErr != nil {
		return
	}
	if errors.Is(werr.err, syscall.EPIPE) {
		// A reader which exited first is no error dash reports: a builtin
		// writing into `... | false` is silent and succeeds (0), as its
		// write would to a pipe the reader closed after reading it.
		return
	}
	r.outErr = werr.err
}

// writeErrWriter keeps the first error a write to the wrapped writer returns.
type writeErrWriter struct {
	w   io.Writer
	err error
}

func (w *writeErrWriter) Write(p []byte) (int, error) {
	n, err := w.w.Write(p)
	if err != nil && w.err == nil {
		w.err = err
	}
	return n, err
}

// closedWriter stands in for an output stream closed by `exec 1>&-`: every
// write fails with EBADF, as a write to the closed descriptor does in dash
// ("echo: I/O error", status 1), instead of being silently discarded.
type closedWriter struct{}

func (closedWriter) Write([]byte) (int, error) { return 0, syscall.EBADF }

// errf reports a builtin's error. When the shell runs a parsed program it
// names where, as sh does ("bssh: 3: shift: can't shift that many"); a
// program typed line by line has no stable line, so the message stands alone.
func (r *Runner) errf(format string, a ...any) {
	if r.curLine > 0 {
		fmt.Fprintf(r.stderr, "%s: %d: ", r.shellName(), r.curLine)
	}
	fmt.Fprintf(r.stderr, format, a...)
}

// shellName is $0 as sh prints it in an error prefix: the script's name, or
// the shell's own when the program did not come from a file.
func (r *Runner) shellName() string {
	if r.filename != "" {
		return r.filename
	}
	return "bssh"
}

// parseErrorText is a parse error's message without its position: dash
// words an eval or dot parse error with no line and column.
func parseErrorText(err error) string {
	var perr syntax.ParseError
	if errors.As(err, &perr) {
		return perr.Text
	}
	return err.Error()
}

// hashPath remembers a bare name's path in the command table, as running
// or looking up a command does in sh; a name with a slash names one file,
// not a search, and is not remembered.
func (r *Runner) hashPath(name, path string) {
	if !strings.ContainsRune(name, '/') {
		r.cmdPaths[name] = path
	}
}

// lookPath finds a command as sh does, remembering a bare name's path in
// the command table: a later lookup, or a `hash` or `type` listing, uses
// the remembered path until `hash -r` or a changed PATH drops it. A lookup
// of another PATH, as `command -p` does, neither uses nor fills the table:
// the remembered path was found on the shell's own PATH.
func (r *Runner) lookPath(name string) (string, error) {
	return r.lookPathEnv(name, r.writeEnv)
}

// lookPathEnv is lookPath searching env. The table applies only when env's
// PATH is the shell's.
func (r *Runner) lookPathEnv(name string, env expand.Environ) (string, error) {
	table := env.Get("PATH").String() == r.writeEnv.Get("PATH").String()
	if table && !strings.ContainsRune(name, '/') {
		if path, ok := r.cmdPaths[name]; ok {
			return path, nil
		}
	}
	path, err := LookPathDir(r.Dir, env, name)
	if err != nil {
		return "", err
	}
	if table {
		r.hashPath(name, path)
	}
	return path, nil
}

// specialErr reports an error of the POSIX special builtin name. In script
// mode it is fatal, as POSIX requires of a non-interactive shell: the shell
// exits with the error's status instead of abandoning the line and carrying
// on (see [Runner.scriptMode] and [endDiscard]). The caller has already
// printed the message. A zero status is not an error, and a return from a
// function or sourced file is not one either.
func (r *Runner) specialErr(name string, code uint8) {
	if !r.scriptMode || code == 0 || r.exit.exiting || r.exit.returning ||
		r.exit.sourced || !slices.Contains(posixSpecialBuiltins, name) {
		return
	}
	// dash does not end the script on a bad signal to trap ("bad trap",
	// status 1), unlike its other special builtin errors: the script
	// carries on. Status 1 is only that error; a bad option is 2.
	if name == "trap" && code == 1 {
		return
	}
	r.exit.code = code
	r.exit.discarding = true
	r.exit.exiting = true
}

// unsupported reports syntax which only other language variants support.
func (r *Runner) unsupported() {
	r.errf("unsupported\n")
	r.exit.code = 1
}

func (r *Runner) stop(ctx context.Context) bool {
	// Some traps trigger on exit, so we do want those to run.
	if r.exit.discarding || r.trapStop || !r.handlingTrap && (r.exit.returning || r.exit.exiting) {
		return true
	}
	for cw := r.cmdSubst; cw != nil; cw = cw.parent {
		if cw.failed.Load() {
			return true
		}
	}
	if err := ctx.Err(); err != nil {
		r.exit.fatal(err)
		return true
	}
	if r.opts[optNoExec] {
		return true
	}
	return false
}

// maxStmtDepth is the maximum number of nested statements.
// Each nested call counted by [maxCallDepth] may itself nest many statements,
// such as a recursive function with a deeply nested body.
const maxStmtDepth = 10_000

func (r *Runner) stmt(ctx context.Context, st *syntax.Stmt) {
	if r.stop(ctx) {
		return
	}
	if r.stmtDepth >= maxStmtDepth {
		r.exit.fatal(fmt.Errorf("statement nesting is deeper than %d levels", maxStmtDepth))
		return
	}
	r.stmtDepth++
	defer func() { r.stmtDepth-- }()
	r.pollChld(ctx)
	r.exit = exitStatus{}
	if st.Disown || st.Coprocess { // zsh's &| or &!, or mksh's |&
		r.unsupported()
	} else if st.Background {
		r2 := r.bgSubshell()
		r2.bgJobs = new(sync.WaitGroup)
		st2 := *st
		st2.Background = false
		r2.bgDropHolds = true
		bg := r.newBgProc()
		parent, stopAfter := ctx, func() bool { return false }
		if r.jobsCtx != nil {
			// The job outlives the statement, keeping only its values.
			parent = context.WithoutCancel(ctx)
		}
		bgCtx, cancel := context.WithCancelCause(parent)
		if r.jobsCtx != nil {
			// Like the SIGHUP which Bash sends its jobs when its terminal hangs up.
			stopAfter = context.AfterFunc(r.jobsCtx, func() { cancel(killSignal(1)) })
			r2.jobsCtx = nil // nested jobs follow the job which started them
		}
		bg.stmt, bg.cancel = &st2, cancel
		// bg.num comes from newBgProc, which reuses a number freed by wait.
		// A plain command call may amount to starting exactly one external
		// program, in which case $! expands to its real PID like in other
		// shells, which fork background statements as child processes.
		// An exec handler reports the program it started through
		// [HandlerContext.ReportBgStart]; a call handler may rewrite the
		// command into something else, so only its absence is assumed.
		if ce, ok := st.Cmd.(*syntax.CallExpr); ok && len(ce.Args) > 0 &&
			r.callHandler == nil {
			bg.started = make(chan int, 1)
			r2.bgStarted = bg.started
		}
		r.bgProcs = append(r.bgProcs, bg)
		r.bgJobs.Go(func() {
			r2.Run(bgCtx, &st2)
			r2.reportBgStart(0) // in case we didn't get to start a program
			r2.exitSubshell(ctx)
			r2.releaseHolds(0)
			if sig, ok := context.Cause(bgCtx).(killSignal); ok {
				r2.exit = exitStatus{code: 128 + uint8(sig)} // like Bash
			}
			*bg.exit = r2.exit
			close(bg.done)
			// The jobs started within this one, including those of its
			// subshells, follow its context; release it once they are done.
			// As each of them waits in turn, this covers all descendants.
			r2.bgJobs.Wait()
			stopAfter()
			cancel(nil)
		})
	} else {
		r.stmtSync(ctx, st)
	}
	// A signal sent to the shell itself runs its trap now that the statement
	// is done, or ends the shell, overriding the statement's own status.
	r.takeShellSignal(ctx)
	r.lastExit = r.exit
}

// stmtHold is a file opened by a redirection, or a process substitution which
// may still be opened, shared by its statement, by exec, and by background
// subshells. The last user to release it closes it.
type stmtHold struct {
	users  atomic.Int32
	closer io.Closer

	// file is the stdin, stdout, or stderr value which uses the hold,
	// or nil to always keep it, as process substitutions are opened by path.
	file any
}

func (h *stmtHold) acquire() { h.users.Add(1) }

func (h *stmtHold) release() {
	if h.users.Add(-1) == 0 {
		h.closer.Close()
	}
}

// cancelCloser lets a process substitution be held like a file.
type cancelCloser context.CancelFunc

func (c cancelCloser) Close() error { c(); return nil }

// hold records a new hold for the current statement.
func (r *Runner) hold(closer io.Closer, file any) *stmtHold {
	h := &stmtHold{closer: closer, file: file}
	h.acquire()
	r.holds = append(r.holds, h)
	return h
}

// releaseHolds releases the holds recorded since there were n of them,
// as their statement is done.
func (r *Runner) releaseHolds(n int) {
	for _, h := range r.holds[n:] {
		h.release()
	}
	r.holds = slices.Delete(r.holds, n, len(r.holds))
}

// inheritedHolds returns the holds a subshell inherits, including exec's.
func (r *Runner) inheritedHolds() []*stmtHold {
	if len(r.keptFiles) == 0 {
		return slices.Clip(r.holds)
	}
	return slices.Concat(r.holds, r.keptFiles)
}

// bgSubshell creates a background subshell which holds what it inherits
// until it calls [Runner.releaseHolds] with zero.
func (r *Runner) bgSubshell() *Runner {
	r2 := r.subshell(true)
	// Its own list, as the parent releases its holds while the subshell runs.
	r2.holds = slices.Clone(r2.holds)
	for _, h := range r2.holds {
		h.acquire()
	}
	return r2
}

// dropUnusedHolds releases the holds before index n which a background
// subshell does not use as stdin, stdout, or stderr, so that e.g. a FIFO's
// reader can see EOF, and returns how many are left.
func (r *Runner) dropUnusedHolds(n int) int {
	kept := r.holds[:0]
	for _, h := range r.holds[:n] {
		switch {
		case h.file == nil,
			!reflect.ValueOf(h.file).Comparable(), // comparing it could panic
			h.file == any(r.stdin), h.file == any(r.stdout), h.file == any(r.stderr):
			kept = append(kept, h)
		default:
			h.release()
		}
	}
	r.holds = slices.Delete(r.holds, len(kept), n)
	return len(kept)
}

// execStarted closes [Runner.execHolds] once a program inherits them,
// like a forking shell, so that e.g. a pipe's reader sees EOF in time.
func (r *Runner) execStarted() {
	// A middleware may use the files after calling the next handler.
	if r.execHandlerIsDefault {
		for _, h := range r.execHolds {
			// Unless shared, e.g. with a process substitution.
			// Closing an [os.File] again on release is a no-op.
			if h.users.Load() == 1 {
				h.closer.Close()
			}
		}
	}
	r.execHolds = nil
}

// reportBgStart is called by a background subshell once we first know whether
// its statement amounts to starting exactly one external program, with its
// process ID, or with zero when that is not the case. No-op for any other
// runner, or when called again. See [Runner.bgStarted].
//
// The parent shell blocks on this report when expanding $!, and we must never
// delay it noticeably nor deadlock with it, so a zero report must happen
// before any operation which could block indefinitely or run arbitrary user
// code, as the call sites explain: expanding a command substitution, calling
// a custom handler, or opening a redirection file, given that e.g. a FIFO
// opened for writing blocks until a reader opens the other end.
func (r *Runner) reportBgStart(pid int) {
	if r.bgStarted != nil {
		r.bgStarted <- pid
		r.bgStarted = nil
	}
}

func (r *Runner) stmtSync(ctx context.Context, st *syntax.Stmt) {
	oldIn, oldOut, oldErr := r.stdin, r.stdout, r.stderr
	n := len(r.holds)
	defer func() { r.releaseHolds(n) }()
	// The position of this statement for errf, restored for the enclosing
	// one when it is done: a function's body reports its own lines.
	oldLine, oldStmt := r.curLine, r.curStmt
	if pos := st.Pos(); pos.IsValid() {
		r.curLine, r.curStmt = pos.Line(), pos
	}
	defer func() { r.curLine, r.curStmt = oldLine, oldStmt }()
	var files []*stmtHold // excluding process substitutions, for exec
	if len(st.Redirs) > 0 {
		r.reportBgStart(0) // opening a file may block
	}
	redirErr := false
	for _, rd := range st.Redirs {
		h, err := r.redir(ctx, rd)
		if err != nil {
			if !r.exit.fatalExit && !errors.Is(err, errRedirReported) {
				// A fatal error from a handler is reported by [Runner.Run],
				// and redir prints its own message for some failures.
				if pe, ok := errors.AsType[*os.PathError](err); ok &&
					(r.offlineIsPathError == nil || !r.offlineIsPathError(pe)) {
					// dash words a redirect's open error with its own verb
					// and reason text; bssh printed Go's `open FILE: reason`.
					r.errf("%s\n", dashOpenError(pe, rd.Op == syntax.RdrIn))
				} else {
					r.errf("%v\n", err)
				}
			}
			// A failed open, or a bad descriptor number, fails the
			// statement with status 2 as dash does; the other unhandled
			// forms keep bssh's status 1, and dash does not end the
			// script for them.
			_, open := errors.AsType[*os.PathError](err)
			if open || errors.Is(err, errRedirReported) {
				r.exit.code = 2
				redirErr = true
			} else {
				r.exit.code = 1
			}
			break
		}
		if h != nil {
			files = append(files, h)
		}
	}
	// dash ends the script on a failed redirection of a special builtin,
	// and with set -e on any failed redirection; the command itself does
	// not run. A plain command's failed redirection only fails its status.
	// `export A=1 > F` is a declaration clause, a special builtin: dash
	// ends on it, and not on `x=1 > F`.
	if redirErr {
		special := false
		switch cm := st.Cmd.(type) {
		case *syntax.DeclClause:
			special = true
		case *syntax.CallExpr:
			special = len(cm.Args) > 0 &&
				slices.Contains(posixSpecialBuiltins, r.literal(cm.Args[0]))
		}
		if r.opts[optErrExit] || special {
			r.exit.discarding = true
			r.exit.exiting = true
		}
	}
	if r.bgDropHolds {
		// The job's own redirections may replace what it inherited.
		r.bgDropHolds = false
		n = r.dropUnusedHolds(n)
	}
	if r.exit.ok() && st.Cmd != nil {
		if _, ok := st.Cmd.(*syntax.CallExpr); ok {
			for _, h := range files {
				// Rather than copied by goroutines while the program runs.
				if f, ok := h.closer.(*os.File); ok && h.file == any(f) {
					r.execHolds = append(r.execHolds, h)
				}
			}
		}
		r.cmd(ctx, st.Cmd)
		r.execHolds = nil
	}
	if st.Negated {
		if r.exit.ok() {
			r.exit.code = 1
		} else {
			r.exit.clear()
		}
	} else if b, ok := st.Cmd.(*syntax.BinaryCmd); ok && (b.Op == syntax.AndStmt || b.Op == syntax.OrStmt) {
	} else if r.exit.discarding {
		// Abandoning the current commands skips the ERR trap.
	} else if !r.exit.ok() && !r.noErrExit {
		r.trapCallback(ctx, r.callbackErr, "error")
		// If the "errexit" option is set and a command failed, exit the shell. Exceptions:
		//
		//   conditions (if <cond>, while <cond>, etc)
		//   part of && or || lists; excluded via "else" above
		//   preceded by !; excluded via "else" above
		if r.opts[optErrExit] {
			r.exit.exiting = true
		}
	}
	if r.keepRedirs {
		// The exec builtin made this statement's redirections apply to the
		// shell itself, so don't undo them, and give it a hold on their files.
		r.keepRedirs = false
		r.fdUndo = nil // the descriptor table changes stay
		for _, h := range files {
			h.acquire()
		}
		r.keptFiles = append(r.keptFiles, files...)
	} else if len(st.Redirs) > 0 {
		r.stdin, r.stdout, r.stderr = oldIn, oldOut, oldErr
		r.undoFds()
	}
}

// exitSubshell cleans up once a subshell is done, without exiting its parent.
// The subshell's EXIT trap runs first, as it does in a forked subshell: sh
// runs it at the subshell's own exit and takes its status, and it does not
// inherit the parent's trap (only a trap set inside the subshell runs).
// A mask the subshell set is put back: the process mask is shared with the
// parent, but a subshell's umask is not, as under sh and bash.
func (r *Runner) exitSubshell(ctx context.Context) {
	if !r.handlingTrap && !r.exit.shellExiting {
		// $? in the trap is the subshell's status, and a trap which runs
		// no exit leaves that status alone.
		code := r.exit.code
		r.exit = exitStatus{code: code}
		r.trapCallback(ctx, r.callbackExit, "exit")
		if !r.exit.exiting {
			r.exit = exitStatus{code: code}
		}
	}
	if r.umaskSaved != nil {
		setProcessUmask(r.umaskOnce, *r.umaskSaved)
		r.umaskSaved = nil
	}
	r.exit.exiting = false
	r.exit.shellExiting = false
	r.exit.discarding = false
	r.exit.returning = false // a return only exits the subshell
	r.exit.trapReturn = false
	r.trapStop = false
	r.closeKeptFiles()
}

// closeKeptFiles closes the files kept open by "exec", as the shell exits.
// A background subshell which inherited one keeps it open until it is done.
func (r *Runner) closeKeptFiles() {
	for _, h := range r.keptFiles {
		h.release()
	}
	r.keptFiles = nil
}

func (r *Runner) cmd(ctx context.Context, cm syntax.Command) {
	if r.stop(ctx) {
		return
	}

	tracingEnabled := r.opts[optXTrace]
	trace := r.tracer()

	switch cm := cm.(type) {
	case *syntax.Block:
		r.stmts(ctx, cm.Stmts)
	case *syntax.Subshell:
		r2 := r.subshell(false)
		r2.stmts(ctx, cm.Stmts)
		r2.exitSubshell(ctx)
		r.exit = r2.exit
	case *syntax.CallExpr:
		// Build new slices, to not modify the caller's AST
		// nor the slices in the alias map.
		args := cm.Args
		if r.opts[optExpandAliases] {
			args = r.expandAliases(args)
		}
		r.lastExpandExit = exitStatus{}
		fields := r.fields(args...)
		if len(fields) == 0 {
			for _, as := range cm.Assigns {
				name := as.Name.Value
				prev := r.lookupVar(name)
				name, vr, err := r.assignVal(name, prev, as, "")
				if err == nil {
					err = r.setVarIn(name, vr, declPlain)
				}
				if err != nil {
					// Like Bash, an assignment error such as writing to a
					// read-only variable abandons the current commands.
					// Like dash, a read-only variable or an OPTIND value
					// which is no number is a fatal error, status 2.
					// An expansion error was already reported where it
					// failed (dash prints it once, with the script and
					// line), so errAbandoned is not reported again.
					if !r.optindErr(err) {
						if err != errAbandoned {
							r.varErr(err)
						}
						r.exit.discard()
						if errors.Is(err, errReadOnly) {
							if r.scriptMode {
								r.exit.code = 2
							}
						}
					}
					break
				}

				if !tracingEnabled {
					continue
				}

				// Strangely enough, it seems like Bash prints original
				// source for arrays, but the expanded value otherwise.
				// We do the same for element assignments like `x[i]=y`,
				// and unlike bash, we print the entire value in `x+=y`.
				if as.Array != nil || as.Index != nil {
					trace.expr(as)
				} else if as.Value != nil {
					trace.stringf("%s=%s", name, quoteBash(vr.String()))
				}
				trace.newLineFlush()
			}
			// If interpreting the last expansion like $(foo) failed,
			// and the expansion and assignments otherwise succeeded,
			// we need to surface that last exit code.
			if r.exit.ok() {
				r.exit = r.lastExpandExit
			}
			break
		}

		origEnv := r.writeEnv
		fatalAssign := false
		if len(cm.Assigns) > 0 {
			oldOptind := r.lookupVar("OPTIND")
			temp, err := r.prefixAssigns(cm.Assigns)
			_, optindBad := errors.AsType[optindError](err)
			if optindBad {
				// dash's fatal `Illegal number`: the command does not run.
				r.optindErr(err)
				fatalAssign = true
			} else if len(fields) > 0 && slices.Contains(posixSpecialBuiltins, fields[0]) && r.Funcs[fields[0]] == nil {
				// POSIX: an assignment prefix before a special builtin
				// stays set, as a plain assignment would, and the
				// builtin then works on the real environment.
				for _, nv := range temp.values {
					if e := r.varErr(origEnv.Set(nv.Name, nv.Variable)); e != nil && err == nil {
						err = e
					}
				}
				// An assignment error is the special builtin's: fatal in
				// script mode.
				fatalAssign = err != nil
				if fatalAssign {
					r.specialErr(fields[0], 1)
				}
			} else {
				r.writeEnv = temp
				// POSIX: an assignment error in a command's prefix is
				// fatal for any command in a non-interactive shell,
				// not only for a special builtin.
				if err != nil && r.scriptMode && !r.exit.exiting &&
					!r.exit.returning && !r.exit.sourced {
					r.exit.code = 1
					r.exit.discarding = true
					r.exit.exiting = true
				}
			}
			if _, ok := temp.own("OPTIND"); ok && !fatalAssign &&
				!slices.Contains(posixSpecialBuiltins, fields[0]) {
				// Like dash, a prefix assignment to OPTIND only lasts
				// for the command; afterwards the old value comes back
				// through the getoptsreset hook, restarting the scan.
				_ = r.optindHook(cm.Pos(), oldOptind.String())
			}
		}
		if !fatalAssign && !r.stop(ctx) {
			trace.call(fields)
			trace.newLineFlush()

			r.call(ctx, cm.Args[0].Pos(), fields)
		}
		r.writeEnv = origEnv
	case *syntax.BinaryCmd:
		switch cm.Op {
		case syntax.AndStmt, syntax.OrStmt:
			oldNoErrExit := r.noErrExit
			r.noErrExit = true
			r.stmt(ctx, cm.X)
			r.noErrExit = oldNoErrExit
			if r.exit.ok() == (cm.Op == syntax.AndStmt) {
				r.stmt(ctx, cm.Y)
			}
		case syntax.Pipe, syntax.PipeAll:
			pr, pw, err := newPipe()
			if err != nil {
				r.exit.fatal(err) // not being able to create a pipe is rare but critical
				return
			}
			r2 := r.subshell(true)
			r2.inLoop = r.inLoop && pipeElemInLoop(cm.X)
			r2.stdout = pw
			if cm.Op == syntax.PipeAll {
				r2.stderr = pw
			} else {
				r2.stderr = r.stderr
			}
			handed := r.execHolds // when running a pipeline element
			r.execHolds = nil
			if handed != nil && r2.stderr == r.stdout {
				handed = nil // the handed pipe end is used by both elements
			}
			var wg sync.WaitGroup
			wg.Go(func() {
				r2.pipeElem(ctx, cm.X, pw, nil)
				r2.exitSubshell(ctx)
			})
			if r.opts[optLastPipe] {
				// Like Bash, the shell holds its stdin while the command runs.
				oldIn := r.stdin
				r.stdin = pr
				r.stmt(ctx, cm.Y)
				r.stdin = oldIn
				pr.Close()
			} else {
				// Like Bash, the last command runs in a subshell too,
				// so `cmd | read x` does not set x in the current shell.
				r3 := r.subshell(false)
				r3.inLoop = r.inLoop && pipeElemInLoop(cm.Y)
				r3.stdin = pr
				r3.pipeElem(ctx, cm.Y, pr, handed)
				r3.exitSubshell(ctx)
				r.exit = r3.exit
				// Its background jobs are not the parent shell's,
				// but keep waiting on any process substitutions it started.
				// Forget those which finished, to not grow without bound.
				r.pipeProcSubsts = slices.DeleteFunc(r.pipeProcSubsts, isDone)
				for _, bg := range r3.bgProcs {
					if bg.procSubst {
						r.pipeProcSubsts = append(r.pipeProcSubsts, bg.done)
					}
				}
				r.pipeProcSubsts = append(r.pipeProcSubsts, r3.pipeProcSubsts...)
			}
			wg.Wait()
			// A pipeline element is a background subshell: it does not put
			// back the mask it set (it may outlive the parent's next umask),
			// so the parent's own mask is restored here, once both elements
			// are done. Without this, `umask 077 | cat` left 077 in the
			// process mask of every later command.
			setProcessUmask(r.umaskOnce, r.umask)
			if r2.exit.fatalExit {
				r.exit.fatal(r2.exit.err) // surface fatal errors immediately
			}
		}
	case *syntax.IfClause:
		// Iterate over the elif and else clauses rather than recursing,
		// as a long chain of them could otherwise overflow the stack.
		for {
			oldNoErrExit := r.noErrExit
			r.noErrExit = true
			r.stmts(ctx, cm.Cond)
			r.noErrExit = oldNoErrExit

			if r.exit.ok() {
				r.stmts(ctx, cm.Then)
				break
			}
			r.exit.clear()
			if cm = cm.Else; cm == nil || r.stop(ctx) {
				break
			}
		}
	case *syntax.WhileClause:
		if cm.Braces || cm.Short { // zsh's alternate forms
			r.unsupported()
			break
		}
		// A loop's status is its last body command's (the last
		// condition's when the body never ran); break and continue
		// leave 0. Unlike bash, the condition that ends the loop does
		// not clear it.
		last := uint8(0)
		for !r.stop(ctx) {
			oldNoErrExit := r.noErrExit
			r.noErrExit = true
			broken := r.loopStmtsBroken(ctx, cm.Cond)
			r.noErrExit = oldNoErrExit
			if broken {
				r.exit.clear()
				break
			}
			stop := r.exit.ok() == cm.Until
			if stop {
				// A `return` or `exit` in the condition is leaving the
				// function or shell, not ending a loop whose status was
				// the last body's: dash keeps its status (`while return
				// 3; do :; done` leaves 3). Clearing it also left an err
				// with code 0, which Run panics on.
				if !r.exit.returning && !r.exit.exiting {
					r.exit = exitStatus{code: last}
				}
				break
			}
			last = r.exit.code
			r.exit.clear()
			if r.loopStmtsBroken(ctx, cm.Do) {
				r.exit.clear()
				break
			}
			last = r.exit.code
		}
	case *syntax.ForClause:
		if cm.Foreach || cm.Short { // zsh's alternate forms
			r.unsupported()
			break
		}
		switch y := cm.Loop.(type) {
		case *syntax.WordIter:
			if y.Name == nil || y.Lparen.IsValid() { // e.g. zsh's multi-name for loops, or for i (words)
				r.unsupported()
				break
			}
			name := y.Name.Value
			items := r.Params // for i; do ...

			inToken := y.InPos.IsValid()
			if inToken {
				items = r.fields(y.Items...) // for i in ...; do ...
			}

			if cm.Select {
				ps3 := cmp.Or(r.envGet(shellReplyPS3Var), shellDefaultPS3)

				for menu := true; ; {
					if menu {
						// display menu
						for i, word := range items {
							r.errf("%d) %v\n", i+1, word)
						}
						menu = false
					}
					r.errf("%s", ps3)

					line, err := r.readLine(ctx, true, '\n', -1)
					if err != nil {
						r.errf("\n")
						r.exit.code = 1
						break
					}
					if len(line) == 0 {
						menu = true // no reply; show the menu again
						continue
					}

					reply := string(line)
					r.setVarString(shellReplyVar, reply)

					value := ""
					if c, _ := strconv.Atoi(reply); c > 0 && c <= len(items) {
						value = items[c-1]
					}
					if r.setVarString(name, value) != nil {
						r.exit.code = 1
						break
					}

					// execute commands until break or return is encountered
					if r.loopStmtsBroken(ctx, cm.Do) {
						break
					}
				}
				break
			}

			for _, field := range items {
				var err error
				if vr := r.lookupVar(name); vr.Kind != expand.NameRef {
					err = r.setVar(name, expand.Variable{Set: true, Exported: vr.Exported, Kind: expand.String, Str: field})
				} else {
					// Like Bash, a nameref refers to each word in turn.
					err = r.setNameRef(name, vr, field, false)
				}
				if err != nil {
					r.exit.code = 1
					break
				}
				trace.stringf("for %s in", y.Name.Value)
				if inToken {
					for _, item := range y.Items {
						trace.string(" ")
						trace.expr(item)
					}
				} else {
					trace.string(` "$@"`)
				}
				trace.newLineFlush()
				if r.loopStmtsBroken(ctx, cm.Do) {
					break
				}
			}
		case *syntax.CStyleLoop:
			if y.Init != nil {
				r.arithm(y.Init)
			}
			for {
				if y.Cond != nil {
					if n, _ := r.arithm(y.Cond); n == 0 {
						break
					}
				}
				if !r.exit.ok() || r.loopStmtsBroken(ctx, cm.Do) {
					break
				}
				if y.Post != nil {
					r.arithm(y.Post)
				}
			}
		}
	case *syntax.RepeatClause: // only with zsh
		r.unsupported()
	case *syntax.FuncDecl:
		if cm.Name == nil { // e.g. zsh's anonymous or multi-name functions
			r.unsupported()
			break
		}
		r.setFunc(cm.Name.Value, cm.Body)
	case *syntax.ArithmCmd:
		if cm.Unsigned { // mksh's ((# expr))
			r.unsupported()
			break
		}
		n, _ := r.arithm(cm.X)
		r.exit.oneIf(n == 0)
	case *syntax.LetClause:
		if tracingEnabled {
			trace.string("let")
			for _, expr := range cm.Exprs {
				trace.stringf(" %s", r.letArgString(trace.printer, expr))
			}
			trace.newLineFlush()
		}
		var val int
		for _, expr := range cm.Exprs {
			var err error
			if val, err = r.arithm(expr); err != nil {
				break // like Bash, stop at the first error
			}
		}
		r.exit.oneIf(val == 0)
	case *syntax.CaseClause:
		if slices.ContainsFunc(cm.Items, func(ci *syntax.CaseItem) bool {
			return ci.Op == syntax.ResumeKorn // mksh's and zsh's ;|
		}) {
			r.unsupported()
			break
		}
		trace.string("case ")
		trace.expr(cm.Word)
		trace.string(" in")
		trace.newLineFlush()
		str := r.literal(cm.Word)
		runNext := false // whether the previous item ended with ";&"
		for _, ci := range cm.Items {
			if !runNext && !slices.ContainsFunc(ci.Patterns, func(word *syntax.Word) bool {
				return r.match(r.pattern(word), str)
			}) {
				continue
			}
			r.stmts(ctx, ci.Stmts)
			switch ci.Op {
			case syntax.Fallthrough: // ";&" runs the next item unconditionally
				runNext = true
			case syntax.Resume: // ";;&" resumes matching
				runNext = false
			default: // ";;" or the last item stop
				return
			}
		}
	case *syntax.TestClause:
		if r.bashTest(ctx, cm.X, false) == "" && r.exit.ok() {
			// to preserve exit status code 2 for regex errors, etc
			r.exit.code = 1
		}
	case *syntax.DeclClause:
		// Like Bash, the arguments are expanded and assigned outside of
		// the temporary environment, which only provides the values of
		// the variables it holds.
		var temp *overlayEnviron
		if len(cm.Assigns) > 0 {
			temp, _ = r.prefixAssigns(cm.Assigns)
		}
		scope := declPlain
		named := false
		var modes []string
		valType := ""
		declQuery := "" // "-f" or "-p" for query mode
		switch cm.Variant.Value {
		case "declare", "typeset":
			// When used in a function, "declare" acts as "local"
			// unless the "-g" option is used.
			if r.inFunc {
				scope = declLocal
			}
		case "local":
			if !r.inFunc {
				// Like dash (and ash): "local: not in a function" is a
				// fatal error with status 2. local is not a POSIX special
				// builtin, so specialErr would not fire for it; the exit
				// is set here, in script mode only (a terminal keeps
				// running, line by line).
				r.errf("local: not in a function\n")
				r.exit.code = 1
				if r.scriptMode {
					r.exit.code = 2
					r.exit.discarding = true
					r.exit.exiting = true
				}
				return
			}
			scope = declLocal
		case "export":
			modes = append(modes, "-x")
		case "readonly":
			modes = append(modes, "-r")
		case "nameref":
			valType = "-n"
		}
		flagsDone := false
		for as := range r.flattenAssigns(cm.Args) {
			if r.stop(ctx) {
				return // like Bash, an error abandons the rest
			}
			// Like Bash, flags are only parsed before the first name,
			// and "--" ends them, so that a name may start with a dash.
			if !flagsDone && as.Name.Value == "--" {
				flagsDone = true
				continue
			}
			if fp := (flagParser{remaining: []string{as.Name.Value}, plus: true}); !flagsDone && fp.more() {
				for fp.more() {
					flag := fp.flag()
					// dash's export and readonly know only -p: every
					// other flag is "Illegal option -X", status 2,
					// fatal as a special builtin's error is. -f (a
					// bash extension, export a function) is no
					// exception: dash rejects it and stops the
					// script, so bssh does too. Its declare has
					// more, but export and readonly are the POSIX
					// ones, and bssh used to accept bash's -x, -r,
					// -a, -g, -n there silently and to blame
					// "declare" for a bad one. local, typeset and
					// nameref are dash's "name: -X: bad variable
					// name" (it has no such options: it reads them
					// as names), status 2.
					switch name := cm.Variant.Value; name {
					case "export", "readonly":
						if flag != "-p" {
							r.errf("%s: Illegal option %s\n", name, flag)
							r.specialErr(name, 2)
							return
						}
					case "local", "typeset", "nameref":
						// local has no options at all in dash: even
						// -a or -p is a name it cannot use.
						r.errf("%s: %s: bad variable name\n", name, flag)
						r.exit.code = 2
						if r.scriptMode {
							r.exit.discarding = true
							r.exit.exiting = true
						}
						return
					}
					switch flag {
					case "-x", "-r":
						modes = append(modes, flag)
					case "-a", "-A", "-n":
						valType = flag
					case "-g":
						scope = declGlobal
					case "-f", "-p":
						declQuery = flag
					default:
						// A bad option is an error with status 2, not fatal
						// outside a function: bash --posix keeps running
						// `declare -Z; echo after`, and names the builtin.
						r.errf("%s: invalid option %q\n", cm.Variant.Value, flag)
						r.exit.code = 2
						return
					}
				}
				continue
			}
			named, flagsDone = true, true
			name := as.Name.Value
			if !syntax.ValidName(name) {
				// dash's words: "export: 1x: bad variable name" for a
				// declaration, but a local assignment is just
				// "1x: bad variable name" (its value is not shown).
				// Either way it is fatal, status 2: a special
				// builtin's error, and local's too.
				if as.Naked || cm.Variant.Value != "local" {
					r.errf("%s: %s: bad variable name\n", cm.Variant.Value, name)
				} else {
					r.errf("%s: bad variable name\n", name)
				}
				r.exit.code = 2
				if r.scriptMode {
					r.exit.discarding = true
					r.exit.exiting = true
				}
				return
			}
			if declQuery == "-f" {
				// declare -f name: print function definition.
				// Bash silently returns exit 1 for missing functions.
				if body := r.Funcs[name]; body != nil {
					r.outf("%s()\n", name)
					printer := syntax.NewPrinter()
					var buf bytes.Buffer
					printer.Print(&buf, body)
					r.outf("%s\n", buf.String())
				} else {
					r.exit.code = 1
				}
				continue
			}
			vr, inTemp := temp.own(name)
			if !inTemp {
				vr = r.lookupVar(name)
			}
			if declQuery == "-p" {
				// declare -p name: print variable with attributes.
				if !vr.Declared() {
					r.errf("declare: %s: not found\n", name)
					r.exit.code = 1
					continue
				}
				r.printDeclare(name, vr)
				continue
			}
			if inTemp {
				// Like Bash, a temporary variable is discarded with its
				// environment, unless it is exported, made read-only, or
				// declared as a local variable which starts from its value.
				if len(modes) == 0 && scope != declLocal {
					continue
				}
			} else if as.Naked && valType != "-n" {
				// Attributes apply to the variable a nameref refers to.
				name, vr = r.resolveName(name)
			}
			// Like Bash, a new local variable starts without a value,
			// inheriting only the export attribute. Like dash, a naked
			// `local x` over a read-only x instead shadows it with a
			// read-only copy: only an assignment to it is an error.
			newLocal := scope == declLocal && !inTemp && !r.writeEnv.localInFunc(name)
			if newLocal {
				if vr.ReadOnly {
					vr = expand.Variable{Exported: vr.Exported, ReadOnly: true, Kind: expand.KeepValue}
				} else {
					vr = expand.Variable{Exported: vr.Exported}
				}
			}
			if as.Naked {
				switch {
				case valType == "-n":
					// A nameref without a target yet; assigning to it
					// sets the target.
					vr.Kind, vr.Str = expand.NameRef, ""
				case valType == "-a" || valType == "-A":
					var err error
					if vr, err = r.convertKind(name, vr, valType); err != nil {
						r.exit.code = 1
						continue
					}
				case newLocal && vr.ReadOnly:
					// A read-only copy keeps the outer value.
				case newLocal || !vr.Declared():
					// Like Bash, declare a string variable without a value.
					vr.Kind = expand.String
				case inTemp:
					// Keep the temporary value.
				default:
					vr.Kind = expand.KeepValue
				}
			} else {
				var err error
				if name, vr, err = r.assignVal(name, vr, as, valType); err != nil {
					if err == errAbandoned {
						// The expansion error already reported by
						// [Runner.expandErr]: dash exits a
						// non-interactive shell with status 2, as it
						// does for a plain assignment.
						r.exit.code = 2
						r.exit.exiting = true
						continue
					}
					r.exit.code = 1
					continue
				}
			}
			if vr.Kind == expand.NameRef && vr.Str != "" {
				if r.checkNameRefTarget(cm.Variant.Value, name, vr.Str, false) != nil {
					r.exit.code = 1
					continue
				}
			}
			for _, mode := range modes {
				switch mode {
				case "-x":
					vr.Exported = true
				case "-r":
					vr.ReadOnly = true
				}
			}
			if err := r.setVarIn(name, vr, scope); err != nil {
				_, optindBad := errors.AsType[optindError](err)
				if optindBad {
					r.optindErr(fmt.Errorf("%s: %w", cm.Variant.Value, err))
				} else {
					r.varErr(fmt.Errorf("%s: %w", cm.Variant.Value, err))
				}
				// Like dash, a read-only variable or an OPTIND value which
				// is no number is a fatal error in a script (status 2, as
				// for an assignment); other declaration errors are 1.
				r.exit.code = 1
				switch {
				case optindBad:
					// dash's fatal `Illegal number` for a write to OPTIND:
					// status 2, abandoning the rest of the line, or the
					// script.
					r.exit.discard()
					r.exit.code = 2
				case errors.Is(err, errReadOnly):
					r.exit.code = 2
					// dash makes local's errors fatal too, though local is
					// not a special builtin.
					if cm.Variant.Value == "local" && r.scriptMode {
						r.exit.discarding = true
						r.exit.exiting = true
					}
				}
			}
		}
		if !named {
			r.listDecls(cm.Variant.Value == "local", modes, valType, declQuery)
		}
		// POSIX special builtins export and readonly take the DeclClause
		// path, not the builtin path in call: their errors (invalid
		// option, re-assigning a read-only variable) are fatal like every
		// other special builtin's in script mode.
		r.specialErr(cm.Variant.Value, r.exit.code)
	case *syntax.TimeClause:
		start := time.Now()
		if cm.Stmt != nil {
			r.stmt(ctx, cm.Stmt)
		}
		format := "%s\t%s\n"
		if cm.PosixFormat {
			format = "%s %s\n"
		} else {
			r.outf("\n")
		}
		real := time.Since(start)
		r.outf(format, "real", elapsedString(real, cm.PosixFormat))
		// TODO: can we do these?
		r.outf(format, "user", elapsedString(0, cm.PosixFormat))
		r.outf(format, "sys", elapsedString(0, cm.PosixFormat))
	default:
		// Should only happen if we forgot a case above.
		r.errf("unhandled command node: %T\n", cm)
		r.exit.code = 1
	}
}

// printDeclare prints a declare command which recreates a variable,
// like Bash's `declare -p`.
// Values are quoted differently than in Bash,
// and associative array keys are sorted.
func (r *Runner) printDeclare(name string, vr expand.Variable) {
	flags := vr.Flags()
	if flags == "" {
		flags = "-"
	}
	r.outf("declare -%s %s", flags, name)
	if !vr.IsSet() {
		r.out("\n")
		return
	}
	switch vr.Kind {
	case expand.Indexed:
		r.out("=(")
		for i, v := range vr.List {
			if i > 0 {
				r.out(" ")
			}
			idx := i
			if vr.Indexes != nil {
				idx = vr.Indexes[i]
			}
			r.outf("[%d]=%s", idx, quoteBash(v))
		}
		r.out(")\n")
	case expand.Associative:
		r.out("=(")
		sep := ""
		for _, k := range slices.Sorted(maps.Keys(vr.Map)) {
			r.outf("%s[%s]=%s", sep, quoteBash(k), quoteBash(vr.Map[k]))
			sep = " "
		}
		r.out(")\n")
	default:
		r.outf("=%s\n", quoteBash(vr.Str))
	}
}

// listDecls lists variables like Bash's declaration builtins when given no names.
// The local builtin lists the local variables of the current function.
func (r *Runner) listDecls(local bool, modes []string, valType, declQuery string) {
	switch {
	case declQuery == "-f":
		// TODO: list all functions, and support -F.
		return
	case !local && len(modes) == 0 && valType == "" && declQuery == "":
		// TODO: list variables and functions like Bash's `set` builtin.
		return
	}
	names := make(map[string]string) // normalized to original names
	for name := range r.writeEnv.Each {
		if syntax.ValidName(name) {
			names[r.writeEnv.normalize(name)] = name
		}
	}
	for _, name := range slices.Sorted(maps.Values(names)) {
		if local && !r.writeEnv.localInFunc(name) {
			continue
		}
		vr := r.lookupVar(name)
		if !vr.Declared() {
			continue
		}
		if !local && !declMatches(vr, modes, valType) {
			continue
		}
		r.printDeclare(name, vr)
	}
}

// listSet prints `set`'s listing with no arguments, as dash does: every
// variable as NAME='value', one per line, sorted by name, and no functions
// (dash keeps functions in the same list, but none is ever printed for
// `set` without arguments). The value is single-quoted with each `'` as
// '"'"', and a variable that is declared but has no value (export/readonly
// with no assignment) is left out; an empty value is `NAME=”`.
func (r *Runner) listSet() {
	names := make(map[string]string) // normalized to original names
	for name := range r.writeEnv.Each {
		if syntax.ValidName(name) {
			names[r.writeEnv.normalize(name)] = name
		}
	}
	for _, name := range slices.Sorted(maps.Values(names)) {
		vr := r.lookupVar(name)
		if !vr.IsSet() {
			continue
		}
		value := vr.String()
		r.outf("%s='%s'\n", name, strings.ReplaceAll(value, "'", `'"'"'`))
	}
}

// declMatches reports whether a declaration builtin with no names lists a variable.
// Like Bash, -a and -A require an array type, and the other attributes
// match any variable which has any of them.
func declMatches(vr expand.Variable, modes []string, valType string) bool {
	switch valType {
	case "-a":
		if vr.Kind != expand.Indexed {
			return false
		}
	case "-A":
		if vr.Kind != expand.Associative {
			return false
		}
	case "-n":
		modes = append(slices.Clip(modes), valType)
	}
	if len(modes) == 0 {
		return true
	}
	for _, mode := range modes {
		switch {
		case mode == "-x" && vr.Exported,
			mode == "-r" && vr.ReadOnly,
			mode == "-n" && vr.Kind == expand.NameRef:
			return true
		}
	}
	return false
}

func (r *Runner) trapCallback(ctx context.Context, callback, name string) {
	if callback == "" {
		return // nothing to do
	}
	if r.handlingTrap {
		return // don't recurse, as that could lead to cycles
	}
	r.handlingTrap = true
	defer func() { r.handlingTrap = false }()

	p := syntax.NewParser()
	// TODO: do this parsing when "trap" is called?
	file, err := p.Parse(strings.NewReader(callback), name+" trap")
	if err != nil {
		r.errf(name+"trap: %v\n", err)
		// ignore errors in the callback
		return
	}
	oldExit, oldLastExit, oldTrapStop := r.exit, r.lastExit, r.trapStop
	r.trapStop = false
	defer func() { r.trapStop = oldTrapStop }()
	r.lastExit = r.exit
	r.scriptStmts(ctx, file.Stmts)
	if r.exit.exiting {
		// The trap itself exited (`trap 'exit 4' EXIT`): sh keeps that
		// status, so do not restore the one from before the trap.
		return
	}
	if r.exit.trapReturn {
		// A `return` in the trap body, not in a function or sourced
		// file the trap calls.
		if name == "exit" {
			// The EXIT trap's return does not change the shell's status:
			// dash keeps the script's own (0 after `echo body`, 1 after
			// `false`), though it does end the rest of the body.
			r.exit, r.lastExit = oldExit, oldLastExit
			return
		}
		// In a signal trap it ends the shell with its status, as exit
		// does (dash: `trap "return 5" USR1` leaves 5, not the next
		// command's).
		r.exit = exitStatus{code: r.exit.code, exiting: true, shellExiting: !r.inSubshell}
		return
	}
	r.exit, r.lastExit = oldExit, oldLastExit // traps on EXIT or ERR should not modify the result
}

// pipeElem runs a pipeline element holding its end of the pipe,
// which a nested pipeline hands to its last element.
func (r *Runner) pipeElem(ctx context.Context, st *syntax.Stmt, end io.Closer, handed []*stmtHold) {
	n := len(r.holds)
	h := r.hold(end, end)
	switch cm := st.Cmd.(type) {
	case *syntax.CallExpr:
		r.execHolds = append(handed, h)
	case *syntax.BinaryCmd:
		if cm.Op == syntax.Pipe || cm.Op == syntax.PipeAll {
			r.execHolds = append(handed, h)
		}
	}
	r.stmt(ctx, st)
	r.releaseHolds(n)
}

// pipeElemInLoop reports whether a pipeline element keeps the enclosing loop.
// Like in Bash, a simple command does, so that break or continue only end
// its subshell, whereas a compound command like { break; } does not.
func pipeElemInLoop(st *syntax.Stmt) bool {
	switch cm := st.Cmd.(type) {
	case *syntax.CallExpr:
		return true
	case *syntax.BinaryCmd: // the elements of a longer pipeline
		return cm.Op == syntax.Pipe || cm.Op == syntax.PipeAll
	}
	return false
}

// prefixAssigns returns a temporary environment for a command's prefix
// assignments, and the first assignment's error, if any. Like in Bash, a
// function sees it as its caller's scope, and each assignment after the
// first expands within it.
func (r *Runner) prefixAssigns(assigns []*syntax.Assign) (*overlayEnviron, error) {
	parent := r.writeEnv
	temp := &overlayEnviron{parent: parent, kind: scopeTemp}
	r.writeEnv = temp
	var firstErr error
	for _, as := range assigns {
		// The temporary variable starts from the string value,
		// so that x+=y appends and arrays are replaced.
		name, prev := r.resolveName(as.Name.Value)
		scalar := expand.Variable{Set: prev.IsSet(), Kind: expand.String, Str: prev.String()}
		name, vr, err := r.assignVal(name, scalar, as, "")
		if err == errAbandoned {
			break
		} else if err != nil {
			continue
		}
		vr.Exported = true // always exported
		if name == "OPTIND" && vr.Kind == expand.String {
			// Like dash's getoptsreset hook, a prefix value restarts the
			// scan too; a rejected one is the caller's fatal error.
			if err := r.optindHook(as.Name.Pos(), vr.Str); err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
		}
		// Like Bash, report any error and run the command anyway.
		if err := r.varErr(temp.set(name, vr)); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	r.writeEnv = parent
	return temp, firstErr
}

func (r *Runner) flattenAssigns(args []*syntax.Assign) iter.Seq[*syntax.Assign] {
	return func(yield func(*syntax.Assign) bool) {
		for _, as := range args {
			// Convert "declare $x" into "declare value".
			// Don't use syntax.Parser here, as we only want the basic
			// splitting by '='.
			if as.Name != nil {
				if !yield(as) {
					return
				}
				continue
			}
			for _, field := range r.fields(as.Value) {
				as := &syntax.Assign{}
				name, val, ok := strings.Cut(field, "=")
				as.Name = &syntax.Lit{Value: name}
				if !ok {
					as.Naked = true
				} else {
					as.Value = expandedWord(val)
				}
				if !yield(as) {
					return
				}
			}
		}
	}
}

// letArgString reproduces one expression of a let clause as bash would print it
// when tracing, that is, as the single quoted word that bash's let receives.
func (r *Runner) letArgString(printer *syntax.Printer, expr syntax.ArithmExpr) string {
	if word, ok := expr.(*syntax.Word); ok {
		return quoteBash(r.literal(word))
	}
	// The printer only prints an arithmetic expression as part of a parent node,
	// so print a let clause holding just this expression and drop the keyword.
	// The keyword borrows the expression's position to stay on the same line.
	// TODO: drop this workaround if [syntax.Printer.Print] learns to print
	// an arithmetic expression on its own.
	var sb strings.Builder
	if err := printer.Print(&sb, &syntax.LetClause{
		Let:   expr.Pos(),
		Exprs: []syntax.ArithmExpr{expr},
	}); err != nil { // should never happen
		panic(err)
	}
	return strings.TrimPrefix(sb.String(), "let ")
}

func (r *Runner) match(pat, name string) bool {
	matcher, err := internal.ExtendedPatternMatcher(pat, pattern.EntireString|pattern.ExtendedOperators)
	if err != nil {
		// A malformed pattern simply does not match, like in bash.
		// Any other error, such as an unsupported extended pattern, is reported.
		if _, ok := errors.AsType[*pattern.SyntaxError](err); !ok {
			r.expandErr(err)
		}
		return false
	}
	return matcher(name)
}

func elapsedString(d time.Duration, posix bool) string {
	if posix {
		return fmt.Sprintf("%.2f", d.Seconds())
	}
	mins := int(d.Minutes())
	sec := math.Mod(d.Seconds(), 60.0)
	return fmt.Sprintf("%dm%.3fs", mins, sec)
}

func (r *Runner) stmts(ctx context.Context, stmts []*syntax.Stmt) {
	for _, stmt := range stmts {
		r.stmt(ctx, stmt)
	}
}

// scriptStmts runs the statements of a script, such as a file or the
// argument to eval. Bash reads and runs a script one line at a time, and an
// error such as assigning to a read-only variable abandons the commands
// being run without exiting the shell, so we skip the rest of the line
// and resume at the next one. With errexit, the shell exits instead.
func (r *Runner) scriptStmts(ctx context.Context, stmts []*syntax.Stmt) {
	// sh parses a script one line at a time, so a statement starting on a
	// later line than the previous one ended is a new parse unit, and
	// aliases defined before it expand in it; see [Runner.cmd].
	oldParse, oldExec := r.aliasParse, r.aliasExec
	var prevEnd syntax.Pos
	for i := 0; i < len(stmts); i++ {
		st := stmts[i]
		if i == 0 || st.Pos().Line() > prevEnd.Line() {
			r.aliasSeq++
			r.aliasParse, r.aliasExec = r.aliasSeq, r.aliasSeq
		}
		prevEnd = st.End()
		r.verboseEcho(st.End().Line())
		r.stmt(ctx, st)
		if !r.endDiscard() {
			continue
		}
		// Only a separator lets the next statement start on the same line.
		for i+1 < len(stmts) && stmts[i].Semicolon.IsValid() &&
			stmts[i+1].Pos().Line() == stmts[i].Semicolon.Line() {
			i++
			prevEnd = stmts[i].End()
		}
	}
	r.aliasParse, r.aliasExec = oldParse, oldExec
	r.verboseEchoRest()
}

// aliasScan is one alias expansion being read: its name, the index just past
// the words it contributed, and whether its value ended in a blank.
type aliasScan struct {
	name  string
	end   int
	blank bool
}

// expandAliases substitutes aliases as sh does while it reads a command. The
// first word is checked, and the check continues through the words an alias
// contributes, so a chain is rescanned until it reaches a word which is not
// an alias. An alias already being read is not expanded again, which ends a
// loop, and one whose value ends in a blank makes the word after it checked
// too. Measured with dash 0.5.12.
func (r *Runner) expandAliases(words []*syntax.Word) []*syntax.Word {
	args := slices.Clone(words)
	var scan []aliasScan
	check := true
	for i := 0; i < len(args); {
		for len(scan) > 0 && i >= scan[len(scan)-1].end {
			if scan[len(scan)-1].blank {
				check = true
			}
			scan = scan[:len(scan)-1]
		}
		name := args[i].Lit()
		als, ok := r.alias[name]
		// An alias only expands text parsed after it was defined.
		if !check || !ok || als.unit >= r.aliasParse || scanHas(scan, name) {
			check = false
			i++
			continue
		}
		n := len(als.args)
		args = slices.Concat(args[:i], als.args, args[i+1:])
		for k := range scan {
			if scan[k].end > i {
				scan[k].end += n - 1
			}
		}
		// An empty value leaves nothing to read: the word is gone.
		if n == 0 {
			continue
		}
		scan = append(scan, aliasScan{name: name, end: i + n, blank: als.blank})
	}
	return args
}

func scanHas(scan []aliasScan, name string) bool {
	for _, s := range scan {
		if s.name == name {
			return true
		}
	}
	return false
}

// verboseEcho prints source lines up to line upto to stderr while `set -v`
// is on, as sh does when it reads them: one line at a time, so a blank line
// or a comment between statements is echoed too, and a line is echoed only
// if -v was already on when it was read (the state before the statement
// ending on it runs). Only a script's own input is echoed: not a function
// body, eval string, sourced file or trap callback, whose text is not
// r.source.
func (r *Runner) verboseEcho(upto uint) {
	if r.source == "" || upto <= r.verboseLine {
		return
	}
	if r.inFunc || r.inSource || r.handlingTrap || r.evalDepth > 0 {
		return
	}
	// A trailing newline ends the last line rather than starting an empty one.
	lines := strings.Split(strings.TrimSuffix(r.source, "\n"), "\n")
	for n := r.verboseLine + 1; n <= upto && int(n) <= len(lines); n++ {
		if r.opts[optVerbose] {
			fmt.Fprintln(r.stderr, lines[n-1])
		}
		r.verboseLine = n
	}
}

// verboseEchoRest echoes what sh reads after the last statement of a piece
// while `set -v` is on: the blank and comment lines up to the next command,
// and that command's line itself, which sh echoes when it reads it, before
// running it. The command's own effect on -v (a `set +v`) applies to the
// lines read after it, which is the next piece.
func (r *Runner) verboseEchoRest() {
	if r.source == "" || !r.opts[optVerbose] {
		return
	}
	// A trailing newline ends the last line rather than starting an empty one.
	lines := strings.Split(strings.TrimSuffix(r.source, "\n"), "\n")
	for n := r.verboseLine + 1; n <= uint(len(lines)); n++ {
		r.verboseLine = n
		fmt.Fprintln(r.stderr, lines[n-1])
		if t := strings.TrimSpace(lines[n-1]); t != "" && !strings.HasPrefix(t, "#") {
			return
		}
	}
}

// endDiscard stops abandoning commands after an error, reporting whether
// the shell carries on rather than exit; see [Runner.scriptStmts].
func (r *Runner) endDiscard() bool {
	if !r.exit.discarding {
		return false
	}
	r.exit.discarding = false
	if r.scriptMode {
		return false
	}
	if r.opts[optErrExit] {
		return false
	}
	r.exit.exiting = false
	return true
}

func (r *Runner) hdocReader(rd *syntax.Redirect) (stdinFile, error) {
	pr, pw, err := newPipe()
	if err != nil {
		return nil, err
	}
	hdoc := r.hdocString(rd)
	// We write to the pipe in a new goroutine,
	// as pipe writes may block once the buffer gets full.
	// We still construct and buffer the entire heredoc first,
	// as doing it concurrently would lead to different semantics and be racy.
	go func() {
		io.WriteString(pw, hdoc)
		pw.Close()
	}()
	return pr, nil
}

// hdocQuotedDelim reports whether a here-document delimiter word is quoted,
// as in "<<'EOF'" or "<<\EOF", which makes its body literal.
// Keep in sync with unquotedWordBytes in the syntax package.
func hdocQuotedDelim(word *syntax.Word) bool {
	for _, wp := range word.Parts {
		switch wp := wp.(type) {
		case *syntax.Lit:
			if strings.Contains(wp.Value, "\\") {
				return true
			}
		case *syntax.SglQuoted, *syntax.DblQuoted:
			return true
		}
	}
	return false
}

// hdocWord returns a here-document body, or one of its lines, as a string.
// A quoted delimiter, as in "<<'EOF'", makes the body literal,
// in which case the parser only gives us literal parts.
func (r *Runner) hdocWord(word *syntax.Word, quoted bool) string {
	if quoted {
		if lit := word.Lit(); lit != "" {
			return lit
		}
	}
	return r.document(word)
}

// hdocString returns the body of a here-document as a string.
func (r *Runner) hdocString(rd *syntax.Redirect) string {
	if rd.Hdoc == nil {
		return "" // an empty here-document
	}
	quoted := hdocQuotedDelim(rd.Word)
	if rd.Op != syntax.DashHdoc {
		return r.hdocWord(rd.Hdoc, quoted)
	}
	// Strip the leading tabs from each line.
	var buf strings.Builder
	var cur []syntax.WordPart
	flushLine := func() {
		buf.WriteString(r.hdocWord(&syntax.Word{Parts: cur}, quoted))
		cur = cur[:0]
	}
	for _, wp := range rd.Hdoc.Parts {
		lit, ok := wp.(*syntax.Lit)
		if !ok {
			cur = append(cur, wp)
			continue
		}
		first := true
		for part := range strings.SplitSeq(lit.Value, "\n") {
			if !first {
				flushLine()
				buf.WriteByte('\n')
			}
			first = false
			if len(cur) == 0 { // not after an expansion or escaped newline
				part = strings.TrimLeft(part, "\t")
			}
			cur = append(cur, &syntax.Lit{Value: part})
		}
	}
	flushLine()
	return buf.String()
}

// fdUndo records a descriptor table change, so a statement which does not
// keep it (only "exec" does) can put the table back.
type fdUndo struct {
	fd  int
	old *os.File
	had bool
}

// fd returns the stream open on descriptor n: the shell's own standard
// streams for 0, 1 and 2, else the table kept by "exec". A stream which is
// a nil file is reported as closed (nil), not as a non-nil interface
// holding a nil pointer: `exec 5>&-; echo x >&5` must fail, and a table
// miss is the same nil pointer.
func (r *Runner) fd(n int) any {
	switch n {
	case 0:
		return nilIfNilFile(r.stdin)
	case 1:
		return nilIfNilFile(r.stdout)
	case 2:
		return nilIfNilFile(r.stderr)
	}
	return nilIfNilFile(r.fdTable[n])
}

// nilIfNilFile reports a closed stream as nil, for [Runner.fd]: an
// interface holding a nil *os.File is not nil itself.
func nilIfNilFile[T any](v T) any {
	switch v := any(v).(type) {
	case nil:
		return nil
	case *os.File:
		if v == nil {
			return nil
		}
		return v
	default:
		return v
	}
}

// setFd opens f on descriptor n, remembering the old file for undo.
func (r *Runner) setFd(n int, f *os.File) {
	if r.fdTable == nil {
		r.fdTable = make(map[int]*os.File)
	}
	old, had := r.fdTable[n]
	r.fdUndo = append(r.fdUndo, fdUndo{fd: n, old: old, had: had})
	if f == nil {
		delete(r.fdTable, n)
	} else {
		r.fdTable[n] = f
	}
}

// undoFds puts the descriptor table back as it was before the last statement.
func (r *Runner) undoFds() {
	for i := len(r.fdUndo) - 1; i >= 0; i-- {
		u := r.fdUndo[i]
		if u.had {
			r.fdTable[u.fd] = u.old
		} else {
			delete(r.fdTable, u.fd)
		}
	}
	r.fdUndo = nil
}

// redir applies a redirection, returning a hold on the file it opened, if any.
func (r *Runner) redir(ctx context.Context, rd *syntax.Redirect) (*stmtHold, error) {
	// Note that Hdoc is nil for an empty here-document.
	if rd.Op == syntax.Hdoc || rd.Op == syntax.DashHdoc {
		pr, err := r.hdocReader(rd)
		if err != nil {
			return nil, err
		}
		if rd.N != nil && rd.N.Value != "0" && rd.N.Value != "1" && rd.N.Value != "2" {
			// A here-document on a descriptor above 2, as
			// `exec 4<<E` then `read <&4`: the shell keeps the
			// pipe on that descriptor instead of making it stdin.
			n, err := strconv.Atoi(rd.N.Value)
			if err != nil || n < 3 {
				return nil, fmt.Errorf("unsupported redirect fd: %v", rd.N.Value)
			}
			r.setFd(n, pr)
			return r.hold(pr, pr), nil
		}
		r.stdin = pr
		return r.hold(pr, pr), nil
	}

	orig := &r.stdout
	if rd.N != nil {
		switch rd.N.Value {
		case "0":
			// Note that the input redirects below always use stdin (0)
			// because we don't support anything else right now.
		case "1":
			// The default for the output redirects below.
		case "2":
			orig = &r.stderr
		default:
			n, err := strconv.Atoi(rd.N.Value)
			if err != nil || n < 3 {
				return nil, fmt.Errorf("unsupported redirect fd: %v", rd.N.Value)
			}
			return r.redirFd(ctx, rd, n)
		}
	}
	arg := r.literal(rd.Word)
	switch rd.Op {
	case syntax.WordHdoc:
		pr, pw, err := newPipe()
		if err != nil {
			return nil, err
		}
		r.stdin = pr
		// We write to the pipe in a new goroutine,
		// as pipe writes may block once the buffer gets full.
		go func() {
			io.WriteString(pw, arg)
			io.WriteString(pw, "\n")
			pw.Close()
		}()
		return r.hold(pr, pr), nil
	case syntax.DplOut:
		if arg == "-" {
			// dash keeps the descriptor closed for the rest of the
			// shell ("exec 1>&-; echo x" is "echo: I/O error", 1),
			// so the stream refuses writes instead of discarding them.
			*orig = closedWriter{}
			if orig == &r.stdout {
				r.closedOut = true
			}
			return nil, nil
		}
		n, err := strconv.Atoi(arg)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("unhandled %v arg: %q", rd.Op, arg)
		}
		// A copy from any descriptor the shell has open, the standard
		// ones included: `2>&0` sends stderr where stdin points, and
		// `>&0` sends stdout there (dash, bash).
		if f := r.fd(n); f != nil {
			if w, ok := f.(io.Writer); ok {
				*orig = w
				return nil, nil
			}
		}
		// A descriptor the shell does not have open, as in
		// `echo x >&9`: dash names it and fails, status 2.
		r.errf("%d: Bad file descriptor\n", n)
		return nil, errRedirReported
	case syntax.RdrIn, syntax.RdrInOut, syntax.RdrOut, syntax.AppOut,
		syntax.RdrAll, syntax.AppAll, syntax.RdrClob, syntax.RdrAllClob:
		// done further below
	case syntax.DplIn:
		if arg == "-" {
			r.stdin = nil // closing the input file
			return nil, nil
		}
		n, err := strconv.Atoi(arg)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("unhandled %v arg: %q", rd.Op, arg)
		}
		if f, ok := r.fd(n).(stdinFile); ok && f != nil {
			r.stdin = f
			return nil, nil
		}
		// A writer which is not a descriptor of this process, such as a
		// session's output, and a descriptor the shell does not have
		// open: dash still accepts `0<&1` (a later read then fails),
		// but names a descriptor above 2 it does not have.
		if n <= 2 {
			r.stdin = nil
			return nil, nil
		}
		r.errf("%d: Bad file descriptor\n", n)
		return nil, errRedirReported
	default:
		return nil, fmt.Errorf("unhandled redirect op: %v", rd.Op)
	}
	mode := os.O_RDONLY
	clobber := rd.Op == syntax.RdrClob || rd.Op == syntax.RdrAllClob
	switch rd.Op {
	case syntax.AppOut, syntax.AppAll:
		mode = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	case syntax.RdrOut, syntax.RdrAll, syntax.RdrClob, syntax.RdrAllClob:
		mode = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	case syntax.RdrInOut:
		mode = os.O_RDWR | os.O_CREATE
	}
	if !clobber && r.opts[optNoClobber] && (rd.Op == syntax.RdrOut || rd.Op == syntax.RdrAll) {
		if err := r.checkNoClobber(ctx, arg); err != nil {
			return nil, err
		}
	}
	f, err := r.open(ctx, arg, mode, 0o666, false)
	if err != nil {
		return nil, err
	}
	switch rd.Op {
	case syntax.RdrIn:
		stdin, err := newStdinFile(f)
		if err != nil {
			return nil, err
		}
		r.stdin = stdin
		return r.hold(f, stdin), nil
	case syntax.RdrInOut:
		// `<>` opens for reading and writing on the named descriptor,
		// fd 0 when there is none (dash).
		var n string
		if rd.N != nil {
			n = rd.N.Value
		}
		switch n {
		case "1":
			r.stdout = f
		case "2":
			r.stderr = f
		default:
			stdin, err := newStdinFile(f)
			if err != nil {
				return nil, err
			}
			r.stdin = stdin
			return r.hold(f, stdin), nil
		}
	case syntax.RdrOut, syntax.AppOut, syntax.RdrClob:
		*orig = f
	case syntax.RdrAll, syntax.AppAll, syntax.RdrAllClob:
		r.stdout = f
		r.stderr = f
	default:
		return nil, fmt.Errorf("unhandled redirect op: %v", rd.Op)
	}
	return r.hold(f, f), nil
}

// dupFd makes a real descriptor of this process which is where stream
// (descriptor src of the shell) points now: a fresh descriptor on the same
// open file description for a file, and for a writer which is not a file
// (a session's output) /dev/stdout or /dev/stderr, which the OS resolves
// when opened.
func (r *Runner) dupFd(src int, stream any) (*os.File, error) {
	if f, ok := stream.(*os.File); ok && f != nil {
		// A fresh descriptor on the same open file description.
		conn, err := f.SyscallConn()
		if err != nil {
			return nil, err
		}
		var fd int
		var dupErr error
		if err := conn.Control(func(orig uintptr) { fd, dupErr = syscall.Dup(int(orig)) }); err != nil {
			return nil, err
		}
		if dupErr != nil {
			return nil, dupErr
		}
		return os.NewFile(uintptr(fd), f.Name()), nil
	}
	// A writer which is not a file, such as a session's output: /dev/stdout
	// names this process's descriptor 1, which is where it writes.
	name := "/dev/stdout"
	if src == 2 {
		name = "/dev/stderr"
	}
	return os.OpenFile(name, os.O_WRONLY, 0)
}

// redirFd applies a redirection on descriptor n, above 2: it opens the file
// in the shell's descriptor table, or copies a descriptor there. Only "exec"
// keeps the change; for any other command it is undone afterwards.
func (r *Runner) redirFd(ctx context.Context, rd *syntax.Redirect, n int) (*stmtHold, error) {
	arg := r.literal(rd.Word)
	switch rd.Op {
	case syntax.DplOut, syntax.DplIn:
		if arg == "-" {
			r.setFd(n, nil) // closing the descriptor
			return nil, nil
		}
		src, err := strconv.Atoi(arg)
		if err != nil || src < 0 {
			return nil, fmt.Errorf("unhandled %v arg: %q", rd.Op, arg)
		}
		if rd.Op == syntax.DplOut {
			// A copy of a descriptor is a real descriptor of this process,
			// not just the shell's table entry: a program started later
			// inherits it, as under sh (exec 3>&1; sh -c 'echo x >&3').
			// 1 and 2 may be writers, not files (a session's output), so
			// the copy is made from what they hold now, an earlier
			// redirection in this statement included.
			f, err := r.dupFd(src, r.fd(src))
			if err != nil {
				if f := r.fd(src); f == nil {
					r.errf("%d: Bad file descriptor\n", src)
				} else {
					r.errf("%d: %v\n", src, err)
				}
				return nil, errRedirReported
			}
			r.setFd(n, f)
			return r.hold(f, f), nil
		}
		f, ok := r.fd(src).(*os.File)
		if !ok || f == nil {
			if r.fd(src) != nil {
				// A reader which is not a file, such as a
				// here-document pipe: the table holds files only.
				return nil, fmt.Errorf("unhandled %v arg: %q", rd.Op, arg)
			}
			r.errf("%d: Bad file descriptor\n", src)
			return nil, errRedirReported
		}
		r.setFd(n, f)
		return nil, nil
	case syntax.RdrIn, syntax.RdrInOut, syntax.RdrOut, syntax.AppOut, syntax.RdrAll, syntax.AppAll, syntax.RdrClob, syntax.RdrAllClob:
	default:
		return nil, fmt.Errorf("unhandled redirect op: %v", rd.Op)
	}
	mode := os.O_RDONLY
	switch rd.Op {
	case syntax.AppOut, syntax.AppAll:
		mode = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	case syntax.RdrOut, syntax.RdrAll, syntax.RdrClob, syntax.RdrAllClob:
		mode = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	case syntax.RdrInOut:
		mode = os.O_RDWR | os.O_CREATE
	}
	if r.opts[optNoClobber] && (rd.Op == syntax.RdrOut || rd.Op == syntax.RdrAll) {
		if err := r.checkNoClobber(ctx, arg); err != nil {
			return nil, err
		}
	}
	f, err := r.open(ctx, arg, mode, 0o666, false)
	if err != nil {
		return nil, err
	}
	file, ok := f.(*os.File)
	if !ok {
		f.Close()
		return nil, fmt.Errorf("unsupported redirect fd: %v", rd.N.Value)
	}
	r.setFd(n, file)
	return r.hold(f, f), nil
}

// checkNoClobber implements set -C: a truncating redirection refuses an
// existing regular file (and a dangling symlink, like sh and bash). Devices,
// fifos and directories are left to open, which matches sh for /dev/null.
func (r *Runner) checkNoClobber(ctx context.Context, path string) error {
	if r.procSubsts.lookup(path) != nil {
		return nil
	}
	if _, err := r.lstat(ctx, path); err == nil {
		info, serr := r.stat(ctx, path)
		if serr == nil && !info.Mode().IsRegular() {
			return nil // device, fifo, directory: let open report or succeed
		}
		if serr != nil && !errors.Is(serr, fs.ErrNotExist) {
			return serr // e.g. an offline member path
		}
		return &os.PathError{Op: "open", Path: path, Err: fs.ErrExist}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (r *Runner) loopStmtsBroken(ctx context.Context, stmts []*syntax.Stmt) bool {
	oldInLoop := r.inLoop
	r.inLoop = true
	defer func() { r.inLoop = oldInLoop }()
	for _, stmt := range stmts {
		r.stmt(ctx, stmt)
		if r.contnEnclosing > 0 {
			r.contnEnclosing--
			return r.contnEnclosing > 0
		}
		if r.breakEnclosing > 0 {
			r.breakEnclosing--
			return true
		}
	}
	return false
}

func (r *Runner) call(ctx context.Context, pos syntax.Pos, args []string) {
	if r.stop(ctx) {
		return
	}
	if r.callHandler != nil {
		var err error
		args, err = r.callHandler(r.handlerCtx(ctx, handlerKindCall, pos), args)
		if err != nil {
			// handler's custom fatal error
			r.exit.fatal(err)
			return
		}
	}
	name := args[0]
	if r.Funcs[name] != nil || r.isBuiltin(name) {
		r.execHolds = nil // the files may be used after any program they start
	}
	if body := r.Funcs[name]; body != nil {
		r.reportBgStart(0) // not one external program
		if !r.enterCall(name, &r.callDepth) {
			return
		}
		// stack them to support nested func calls
		oldParams := r.Params
		r.Params = args[1:]
		// Like dash's evalfun, the body's getopts scan starts over and the
		// caller's scan is restored on return; OPTIND itself is a global
		// variable, so the body's writes stay visible.
		oldOptState := r.optState
		r.optState = getopts{optind: 1, optoff: -1}
		oldInFunc := r.inFunc
		r.inFunc = true

		// A function body is text parsed at its definition, so aliases
		// expand there as they would have then, not as at the call.
		oldParse := r.aliasParse
		if unit, ok := r.funcUnit[body]; ok {
			r.aliasParse = unit
		}
		// Functions run in a nested scope.
		origEnv := r.writeEnv
		r.writeEnv = &overlayEnviron{parent: r.writeEnv, kind: scopeFunc}

		r.stmt(ctx, body)
		r.aliasParse = oldParse

		r.writeEnv = origEnv

		r.Params = oldParams
		r.optState = oldOptState
		r.inFunc = oldInFunc
		r.callDepth--
		r.exit.returning = false
		return
	}
	if r.isBuiltin(name) {
		r.reportBgStart(0) // not one external program
		exiting := r.exit.exiting
		exit := r.builtin(ctx, pos, name, args[1:])
		if r.exit.exiting && !exiting {
			// An expansion error within the builtin, like in the subscript
			// of `unset 'a[1/0]'`, abandons the line or exits the shell.
			return
		}
		r.exit = exit
		if r.testNumErr {
			// A bad numeric operand fails the test itself with status 2,
			// which oneIf would otherwise turn into 1 for a false result.
			r.testNumErr = false
			r.exit.code = 2
		}
		// A dot or eval whose sourced commands merely failed propagates
		// their status; only its own errors are fatal, and it marks those
		// where they happen.
		if name != "." && name != "eval" && name != "source" {
			r.specialErr(name, exit.code)
		}
		return
	}
	r.exec(ctx, pos, args)
}

// maxCallDepth is the maximum number of nested function calls and sourced files,
// similar to FUNCNEST in Bash and Zsh. Nested eval calls are limited separately.
const maxCallDepth = 1000

// enterCall increments depth, or reports false along with
// a fatal error if [maxCallDepth] is reached.
func (r *Runner) enterCall(name string, depth *int) bool {
	if *depth >= maxCallDepth {
		r.exit.fatal(fmt.Errorf("%s: maximum nesting level exceeded (%d)", name, maxCallDepth))
		return false
	}
	*depth++
	return true
}

func (r *Runner) exec(ctx context.Context, pos syntax.Pos, args []string) {
	r.exit.fromHandlerError(r.execHandler(r.handlerCtx(ctx, handlerKindExec, pos), args))
}

// execEnv runs args as exec does, but with env in place of the shell's
// environment: `command -p` searches the default path this way.
func (r *Runner) execEnv(ctx context.Context, pos syntax.Pos, env expand.Environ, args []string) {
	hc := r.handlerCtx(ctx, handlerKindExec, pos)
	old := HandlerCtx(hc)
	old.Env = env
	r.exit.fromHandlerError(r.execHandler(WithHandlerContext(hc, old), args))
}

// commandPath returns the environment `command -p` uses: env with PATH set
// to defPath, and DEBUG and ENV unset, since dash does not read them from
// such a command.
func commandPath(env expand.Environ, defPath string) expand.Environ {
	vr := env.Get("PATH")
	if vr.IsSet() && vr.String() == defPath {
		return env
	}
	list := execEnv(env)
	list = slices.DeleteFunc(list, func(pair string) bool {
		name, _, _ := strings.Cut(pair, "=")
		return name == "PATH" || name == "DEBUG" || name == "ENV"
	})
	list = append(list, "PATH="+defPath)
	return expand.ListEnviron(list...)
}

func (r *Runner) open(ctx context.Context, path string, flags int, mode os.FileMode, print bool) (io.ReadWriteCloser, error) {
	// The path of an active process substitution is opened by its own
	// handler; for example, the named pipes created by the default handler
	// can only be opened directly via [os.OpenFile].
	if open := r.procSubsts.lookup(path); open != nil {
		return open(ctx, flags)
	}

	mode &^= r.umask // like bash, apply the shell's umask to created files
	f, err := r.openHandler(r.handlerCtx(ctx, handlerKindOpen, todoPos), path, flags, mode)
	// TODO: support wrapped PathError returned from openHandler.
	if pe, ok := errors.AsType[*os.PathError](err); ok {
		// The open handler joins a relative path with the shell's
		// directory, so the error names the joined path; dash names the
		// path as the user typed it.
		if pe.Path != path && absPath(r.Dir, path) == pe.Path {
			pe = &os.PathError{Op: pe.Op, Path: path, Err: pe.Err}
			err = pe
		}
		if print {
			// dash words a redirect's open error as `cannot open FILE:
			// REASON` for input and `cannot create FILE: REASON` for
			// output, with its own short reason text. bssh printed Go's
			// `open FILE: reason`, which the owner's usage log kept
			// failing on. `$(<file)` reads, as dash's `cannot open` shows.
			r.errf("%s\n", dashOpenError(pe, flags&(os.O_WRONLY|os.O_RDWR) == 0))
		}
		return nil, err
	}
	if err != nil { // handler's custom fatal error
		r.exit.fatal(err)
	}
	return f, nil
}

// dashOpenError words a failed redirect open as dash does: "cannot open" for
// an input redirection, "cannot create" otherwise, and dash's reason text
// ("No such file", "Directory nonexistent", "File exists", ...) instead of
// Go's errno string.
func dashOpenError(pe *os.PathError, in bool) string {
	verb := "cannot create"
	if in {
		verb = "cannot open"
	}
	reason := pe.Err
	switch {
	case errors.Is(reason, fs.ErrNotExist):
		if in {
			reason = errors.New("No such file")
		} else {
			reason = errors.New("Directory nonexistent")
		}
	case errors.Is(reason, fs.ErrExist):
		reason = errors.New("File exists")
	case errors.Is(reason, fs.ErrPermission):
		reason = errors.New("Permission denied")
	case errors.Is(reason, syscall.ENOTDIR):
		// A component of the path is a file. dash words it as if the path
		// did not exist: "No such file" (input), "Directory nonexistent".
		if in {
			reason = errors.New("No such file")
		} else {
			reason = errors.New("Directory nonexistent")
		}
	case strings.Contains(reason.Error(), "is a directory"):
		// EISDIR has no portable errors.Is target (it is a syscall.Errno
		// on unix); its text is the only cross-platform handle.
		reason = errors.New("Is a directory")
	default:
		// Other errnos (ENOTDIR, ELOOP, ENAMETOOLONG, ...) keep the C
		// library's text as dash prints it, capitalized, instead of Go's
		// lower-case one.
		if text := strerrorText(reason); text != "" {
			reason = errors.New(text)
		}
	}
	return fmt.Sprintf("%s %s: %s", verb, pe.Path, reason)
}

func (r *Runner) stat(ctx context.Context, name string) (fs.FileInfo, error) {
	path := absPath(r.Dir, name)
	return r.statHandler(r.handlerCtx(ctx, handlerKindStat, todoPos), path, true)
}

func (r *Runner) lstat(ctx context.Context, name string) (fs.FileInfo, error) {
	path := absPath(r.Dir, name)
	return r.statHandler(r.handlerCtx(ctx, handlerKindStat, todoPos), path, false)
}

func (r *Runner) access(ctx context.Context, name string, mode AccessMode) error {
	path := absPath(r.Dir, name)
	return r.accessHandler(r.handlerCtx(ctx, handlerKindAccess, todoPos), path, mode)
}

// shellSignal is the one shell these runners make up: a subshell is a copy of
// the Runner, run as a goroutine, so a signal sent to $$ reaches the shell
// whichever copy sent it, as it does in sh where $$ names one process.
// The signals are recorded here and the shell runs their traps or ends at the
// next statement boundary.
type shellSignal struct {
	mu      sync.Mutex
	owner   *Runner // the shell which runs the traps; nil in a subshell
	pending []uint8 // the signals waiting for the boundary, in arrival order

	// cancelRun ends the command running now: an untrapped fatal signal
	// delivered to the process cancels the run's context, so a foreground
	// command is ended at once, as sh ends it, not at its own end. It is
	// its own pointer, set once by PendingSignals and replaced under mu by
	// each Run (the runner is reset per Run, so it cannot live there).
	cancelRun *atomic.Pointer[context.CancelCauseFunc]

	// traps is the shell's sigTrap as the process signal handler reads it,
	// under mu: the handler knows whether the signal is trapped before it
	// may cancel the command running.
	traps map[uint8]string
}

// bindShellSignal makes r the shell which runs the traps recorded by itself
// and its subshells. Only the top-level runner binds it, once in Run.
func (r *Runner) bindShellSignal() {
	r.shellSignal.mu.Lock()
	if r.shellSignal.owner == nil {
		r.shellSignal.owner = r
	}
	r.shellSignal.mu.Unlock()
}

// ownTrap reports whether r is the shell which runs traps: the top-level
// runner, or a standalone subshell made by [Runner.Subshell].
func (r *Runner) ownTrap() bool {
	r.shellSignal.mu.Lock()
	defer r.shellSignal.mu.Unlock()
	return r.shellSignal.owner == nil || r.shellSignal.owner == r
}

// addPending records sig as waiting for the statement boundary, once: sh
// keeps one pending signal of each kind and runs its trap once.
func addPending(q *[]uint8, sig uint8) {
	for _, p := range *q {
		if p == sig {
			return
		}
	}
	*q = append(*q, sig)
}

// popPending removes and returns the lowest pending signal, or zero: sh runs
// the pending traps in ascending signal order, not in arrival order.
func popPending(q *[]uint8) uint8 {
	if len(*q) == 0 {
		return 0
	}
	low := 0
	for i, sig := range *q {
		if sig < (*q)[low] {
			low = i
		}
	}
	sig := (*q)[low]
	*q = append((*q)[:low], (*q)[low+1:]...)
	return sig
}

// trapSignal records a signal sent to the shell itself. Like sh, the trap
// runs once the current statement is done, carrying on afterwards.
func (r *Runner) trapSignal(sig uint8) {
	if _, ok := r.sigTrap[sig]; !ok {
		return
	}
	addPending(&r.stmtPending, sig)
}

// killSelf sends sig to the shell itself, as `kill -TERM $$` does. The shell
// is one process however many subshells it runs, so the signal is decided by
// the runner which owns the traps: a subshell passes it on.
func (r *Runner) killSelf(sig uint8) {
	if !r.ownTrap() {
		r.shellSignal.mu.Lock()
		addPending(&r.shellSignal.pending, sig)
		r.shellSignal.mu.Unlock()
		return
	}
	r.killOwn(sig)
}

// killOwn is [Runner.killSelf] for the runner which owns the traps. A signal
// with a trap sets it aside for the trap, and an ignored one does nothing; a
// zero signal only checks that the process exists, which it does; anything
// else ends the shell like sh does, with 128+n.
func (r *Runner) killOwn(sig uint8) {
	switch cb, ok := r.sigTrap[sig]; {
	case sig == 9:
		// KILL cannot be caught or ignored: sh accepts `trap CMD KILL`
		// (and lists it) but `kill -9 $$` still ends the shell with
		// 137. STOP is the same, but its honest emulation is stopping
		// the process, which the shell cannot do from a goroutine; its
		// divergence stays in tests/corpus/known-divergence.
		r.exit = exitStatus{code: 128 + sig, exiting: true}
	case ok && cb != "":
		r.trapSignal(sig)
	case ignoredByDefault(sig):
		// CHLD, WINCH, URG and CONT are ignored in the shell, as in
		// sh: kill -WINCH $$ neither ends the shell nor fires
		// anything. PIPE is not here: an explicit kill -PIPE $$
		// still ends the shell with 141, as in dash, while a
		// kernel-delivered SIGPIPE is dropped in PendingSignals.
	case ok:
		// ignored: trap ''
	default:
		r.exit = exitStatus{code: 128 + sig, exiting: true}
	}
}

// takeShellSignal runs the trap of a signal sent to the shell itself, or ends
// the shell for an untrapped fatal one, now that the previous statement is
// done: sh runs a trap at the statement boundary, not in the middle of it.
// Pending signals run one per boundary, in ascending order like sh, so the
// next boundary sees the rest.
func (r *Runner) takeShellSignal(ctx context.Context) {
	if !r.ownTrap() || r.handlingTrap {
		return
	}
	if len(r.stmtPending) == 0 {
		r.shellSignal.mu.Lock()
		if r.shellSignal.owner == r {
			for _, sig := range r.shellSignal.pending {
				addPending(&r.stmtPending, sig)
			}
			r.shellSignal.pending = nil
		}
		r.shellSignal.mu.Unlock()
	}
	// A signal delivered to the whole process (an outside kill, a service
	// stop) is the shell's own, like one sent to $$.
	if r.pendingSignal != nil {
		for sig := r.pendingSignal(); sig != 0; sig = r.pendingSignal() {
			// CHLD is already run by pollChld at the statement
			// boundary: the process signal only repeats the job
			// completion it saw, so adding it would run the trap
			// twice for one job, as sh does not.
			if sig == 17 {
				continue
			}
			// Recorded for the boundary like one sent to $$, but a
			// trapped one does not override a command's own status:
			// sh runs the trap and the script's exit still counts.
			if _, trapped := r.sigTrap[sig]; trapped {
				addPending(&r.stmtPending, sig)
			} else {
				r.killOwn(sig)
			}
		}
	}
	sig := popPending(&r.stmtPending)
	if sig == 0 {
		return
	}
	if cb, ok := r.sigTrap[sig]; ok {
		r.trapCallback(ctx, cb, signalName(int(sig))+" trap")
		return
	}
	r.exit = exitStatus{code: 128 + sig, exiting: true}
}
