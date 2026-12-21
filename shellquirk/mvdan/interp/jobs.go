// Copyright (c) 2026, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

package interp

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// A job is a background shell running as a goroutine rather than a process,
// so the kill builtin cancels it with any signal which terminates a process.
// Nothing is ever stopped, so fg and bg only word dash's errors: see
// [Runner.fgBgBuiltin].

// signalNames are the signal numbers Linux gives a name to, indexed by
// number, as dash and bash list them. A zero name is a number with none:
// signal 16 has no portable name, and 32 and 33 are Linux's real-time
// signal range reserved for the kernel. Above 64 the real-time signals are
// named RTMIN+n up to RTMAX-n around them, see signalName.
var signalNames = [...]string{
	1: "HUP", 2: "INT", 3: "QUIT", 4: "ILL", 5: "TRAP", 6: "ABRT", 7: "BUS", 8: "FPE",
	9: "KILL", 10: "USR1", 11: "SEGV", 12: "USR2", 13: "PIPE", 14: "ALRM", 15: "TERM",
	17: "CHLD", 18: "CONT", 19: "STOP", 20: "TSTP", 21: "TTIN", 22: "TTOU", 23: "URG",
	24: "XCPU", 25: "XFSZ", 26: "VTALRM", 27: "PROF", 28: "WINCH", 29: "IO", 30: "PWR", 31: "SYS",
}

// The real-time signal range on Linux, x86_64.
const (
	rtMin = 34
	rtMax = 64
)

// signalName is the name kill -l prints for a signal number: the table's
// name, RTMIN+n or RTMAX-n inside the real-time range, or the number itself
// when it has no name.
func signalName(n int) string {
	switch {
	case n >= rtMin && n <= rtMax:
		switch {
		case n == rtMin:
			return "RTMIN"
		case n == rtMax:
			return "RTMAX"
		case n-rtMin <= rtMax-n:
			return "RTMIN+" + strconv.Itoa(n-rtMin)
		}
		return "RTMAX-" + strconv.Itoa(rtMax-n)
	case n > 0 && n < len(signalNames) && signalNames[n] != "":
		return signalNames[n]
	}
	return strconv.Itoa(n)
}

// signalWords are the descriptions dash's jobs listing gives a signal death,
// as glibc's strsignal names them on Linux. Signals not listed (STOP, CONT,
// CHLD, ...) never kill a process, so jobs never shows them.
var signalWords = [...]string{
	1: "Hangup", 2: "Interrupt", 3: "Quit", 4: "Illegal instruction",
	5: "Trace/breakpoint trap", 6: "Aborted", 7: "Bus error",
	8: "Floating point exception", 9: "Killed", 10: "User defined signal 1",
	11: "Segmentation fault", 12: "User defined signal 2", 13: "Broken pipe",
	14: "Alarm clock", 15: "Terminated", 24: "CPU time limit exceeded",
	25: "File size limit exceeded", 26: "Virtual timer expired",
	27: "Profiling timer expired", 28: "Window changed", 29: "I/O possible",
	30: "Power failure", 31: "Bad system call",
}

// signalWord is strsignal for a signal number, as dash's jobs listing shows
// it: the table's description, "Real-time signal n" in the real-time range,
// or the number itself when it has no name.
func signalWord(n int) string {
	switch {
	case n >= rtMin:
		return "Real-time signal " + strconv.Itoa(n-rtMin)
	case n > 0 && n < len(signalWords) && signalWords[n] != "":
		return signalWords[n]
	}
	return strconv.Itoa(n)
}

// signalSpec is the sigspec kill -s or -SIG takes: a number up to the
// real-time maximum, or a name as kill -l lists it (TERM, RTMIN+1, RTMAX-3),
// any case and without the SIG prefix, as dash accepts them.
func signalSpec(s string) (uint8, bool) {
	if n, err := strconv.Atoi(s); err == nil {
		return uint8(n), n >= 0 && n <= rtMax
	}
	up := strings.ToUpper(s)
	if n := slices.Index(signalNames[:], up); n > 0 {
		return uint8(n), true
	}
	// The real-time signals are named as kill -l names them: RTMIN or
	// RTMAX alone, else RTMIN+n below the middle and RTMAX-n above it,
	// with no leading zero or zero offset (dash looks the name up in
	// its table, so RTMIN+0 and RTMAX-15 are bad).
	if sig, ok := rtName(up); ok {
		return sig, true
	}
	return 0, false
}

// killSignal is the cause with which the kill builtin cancels a job.
type killSignal uint8

func (s killSignal) Error() string {
	if name := signalName(int(s)); name != strconv.Itoa(int(s)) {
		return "SIG" + name
	}
	return "signal " + strconv.Itoa(int(s))
}

// listSignal is the sigspec kill -l takes: a number, or the 128+n form of a
// signal death, as sh accepts it, named as signalName names it. A name is not
// accepted, as in sh.
func listSignal(s string) (string, bool) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return "", false
	}
	switch {
	case n > 128 && n <= 128+rtMax:
		n -= 128
	case n <= 0 || n > rtMax:
		return "", false
	}
	return signalName(n), true
}

// rtOffset parses "" as 0, "+n" as n and "-n" as -n.
func rtOffset(rest string) (int, bool) {
	if rest == "" {
		return 0, true
	}
	if rest[0] != '+' && rest[0] != '-' {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil
}

// rtName is the sigspec of a real-time signal named RTMIN, RTMAX, RTMIN+n
// or RTMAX-n, any case. It is accepted only as signalName spells it, which
// is the lookup dash does: one of its table's entries.
func rtName(up string) (uint8, bool) {
	rest, ok := strings.CutPrefix(up, "RTMIN")
	base := rtMin
	if !ok {
		rest, ok = strings.CutPrefix(up, "RTMAX")
		base = rtMax
	}
	if !ok {
		return 0, false
	}
	n, ok := rtOffset(rest)
	if !ok || base+n < rtMin || base+n > rtMax {
		return 0, false
	}
	if !strings.EqualFold(signalName(base+n), up) {
		return 0, false
	}
	return uint8(base + n), true
}

// parseSignal is the sigspec trap takes: a number up to the real-time
// maximum, or a signal name in any case but without a SIG prefix (dash
// rejects "SIGTERM" and "sigterm"), or a real-time signal named as
// rtName reads it. It is signalSpec: dash's trap and kill look a name
// up in the same table, so RTMIN+0 or RTMAX-15 is bad in both.
func parseSignal(s string) (uint8, bool) {
	if n, err := strconv.Atoi(s); err == nil {
		// 0 is the null signal, which trap reads as EXIT.
		return uint8(n), n >= 0 && n <= rtMax
	}
	up := strings.ToUpper(s)
	if n := slices.Index(signalNames[:], up); n > 0 {
		return uint8(n), true
	}
	return rtName(up)
}

// validSignal reports whether n names a real signal: a positive number up
// to the real-time maximum.
func validSignal(n int) bool {
	return n > 0 && n <= rtMax
}

// ignoredByDefault reports whether a signal's default action is to be
// ignored, as sh sees it: the null signal, plus CHLD, WINCH, URG, CONT,
// TSTP, TTIN and TTOU. kill of one neither ends the shell nor fires a trap
// unless the shell sets one.
//
// SIGPIPE is not here: its default action ends a process. sh, though,
// ignores it in the shell itself, and only its children die of it, so a
// builtin writing into a pipe with no reader gets EPIPE, the kernel
// delivers SIGPIPE, and the script carries on (`echo hi | false` is status
// 1, not 141). An explicit `kill -PIPE $$` still ends the shell with 141,
// as in dash, because killOwn handles that path itself.
func ignoredByDefault(sig uint8) bool {
	switch sig {
	case 0, 17, 18, 20, 21, 22, 23, 28:
		// 0 null, 17 CHLD, 18 CONT, 20 TSTP, 21 TTIN, 22 TTOU,
		// 23 URG, 28 WINCH
		return true
	}
	return false
}

// trapQuote quotes a trap callback for `trap`'s listing the way sh does: a
// single-quoted string, where each run of embedded single quotes is closed,
// emitted in double quotes, and followed by a reopened single quote
// ('it'"'"'s'), so the line reads back without expanding anything.
func trapQuote(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for i := 0; i < len(s); {
		if s[i] != '\'' {
			b.WriteByte(s[i])
			i++
			continue
		}
		j := i
		for j < len(s) && s[j] == '\'' {
			j++
		}
		b.WriteString(`'"`)
		b.WriteString(s[i:j])
		b.WriteByte('"')
		if j < len(s) {
			b.WriteByte('\'')
		}
		i = j
	}
	if s == "" || s[len(s)-1] != '\'' {
		b.WriteByte('\'')
	}
	return b.String()
}

func isDone(done chan struct{}) bool {
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// waitDone waits for a job to finish, unless the context is cancelled first,
// as a job may outlive it; see [BackgroundContext]. In that case, it sets exit
// as fatal and returns false.
func waitDone(ctx context.Context, done chan struct{}, exit *exitStatus) bool {
	select {
	case <-done:
		return true
	case <-ctx.Done():
		exit.fatal(ctx.Err())
		return false
	}
}

func jobText(bg *bgProc) string {
	var sb strings.Builder
	syntax.NewPrinter(syntax.SingleLine(true)).Print(&sb, bg.stmt)
	return sb.String()
}

// jobList returns the jobs not yet disowned nor reported as finished.
func (r *Runner) jobList() []*bgProc {
	var jobs []*bgProc
	for i := range r.bgProcs {
		if bg := &r.bgProcs[i]; !bg.procSubst && !bg.hidden {
			jobs = append(jobs, bg)
		}
	}
	return jobs
}

// pollChld runs the CHLD trap once for each finish since the last run: a
// finished background job, or a foreground child recorded in pendingChld
// (see [Runner.reportForeground]). Every finished job is marked seen so a
// batch of finishes coalesces into one run, like the real signal. Jobs and
// children finished before the trap was set are marked by
// [Runner.markChldSeen], so only completions after it fire it.
func (r *Runner) pollChld(ctx context.Context) {
	cb, ok := r.sigTrap[17]
	if !ok || cb == "" {
		return
	}
	fired := false
	for i := range r.bgProcs {
		bg := &r.bgProcs[i]
		if bg.procSubst || bg.chldSeen || !isDone(bg.done) {
			continue
		}
		bg.chldSeen = true
		fired = true
	}
	if r.handlingTrap {
		return
	}
	if fired {
		r.trapCallback(ctx, cb, "CHLD")
	}
	// A foreground child's finish is one signal too, and sh runs the trap
	// for it with $? set to the child's status. Its own poll inside the trap
	// does nothing: handlingTrap is set.
	for _, code := range r.pendingChld {
		r.pendingChld = r.pendingChld[1:]
		r.lastExit = exitStatus{code: code}
		r.trapCallback(ctx, cb, "CHLD")
	}
}

// reportForeground records a foreground child's exit status for the CHLD
// trap, which sh runs before the next statement with $? set to it. Like the
// signal, it is only remembered when the trap is set and the runner owns it
// (not a subshell, whose child is the parent's): a trap set later does not
// fire for a command which already ended.
func (r *Runner) reportForeground(code uint8) {
	if _, ok := r.sigTrap[17]; ok && r.ownTrap() {
		r.pendingChld = append(r.pendingChld, code)
	}
}

// markChldSeen records every currently finished job or child as seen, so a
// CHLD trap set now does not fire for ones which already ended.
func (r *Runner) markChldSeen() {
	for i := range r.bgProcs {
		if bg := &r.bgProcs[i]; bg.chldSeen || (!bg.procSubst && isDone(bg.done)) {
			bg.chldSeen = true
		}
	}
	r.pendingChld = nil
}

// findJob finds a job by a spec such as %1, %+, or %-, or by what $!
// expanded to. Like dash, a %name never matches by command prefix.
func (r *Runner) findJob(spec string) (*bgProc, error) {
	rest, ok := strings.CutPrefix(spec, "%")
	if !ok {
		// TODO: allow signalling other processes behind an option; see #171.
		if bg, _ := r.lookupBgProc(spec); bg != nil && !bg.procSubst {
			return bg, nil
		}
		return nil, fmt.Errorf("%s: no such job", spec)
	}
	jobs := r.jobList()
	var match *bgProc
	switch n, err := strconv.Atoi(rest); {
	case rest == "" || rest == "%" || rest == "+":
		if len(jobs) > 0 {
			match = jobs[len(jobs)-1]
		}
	case rest == "-":
		if len(jobs) > 1 {
			match = jobs[len(jobs)-2]
		}
	case err == nil:
		if i := slices.IndexFunc(jobs, func(bg *bgProc) bool { return bg.num == n }); i >= 0 {
			match = jobs[i]
		}
	}
	if match == nil {
		// dash names the missing current or previous job, not the spec.
		switch rest {
		case "", "%", "+", ";":
			return nil, fmt.Errorf("No current job")
		case "-":
			return nil, fmt.Errorf("No previous job")
		}
		return nil, fmt.Errorf("No such job: %s", spec)
	}
	return match, nil
}

// findJobs is like [Runner.findJob] for many specs, reporting the ones not
// found as errors of the named builtin. Like dash, a %job that names no job
// is a usage error (2) and a bare pid that names no job is a plain failure
// (1); the last failure's status is the builtin's.
func (r *Runner) findJobs(name string, specs []string) (jobs []*bgProc, exit exitStatus) {
	for _, spec := range specs {
		if bg, err := r.findJob(spec); err != nil {
			r.errf("%s: %v\n", name, err)
			exit.code = 1
			if strings.HasPrefix(spec, "%") {
				exit.code = 2
			}
		} else {
			jobs = append(jobs, bg)
		}
	}
	return jobs, exit
}

// jobsTable is jobList for numbering and the jobs builtin: like dash, a job
// a wait has collected is listed as Done until the next call, which then
// drops it, freeing its number for the next background job.
func (r *Runner) jobsTable() []*bgProc {
	jobs := r.jobList()
	kept := jobs[:0]
	for _, bg := range jobs {
		if bg.waited && bg.notified {
			bg.hidden = true
			continue
		}
		kept = append(kept, bg)
	}
	return kept
}

// fgBgBuiltin words fg and bg as dash does when there is no job control:
// only the first argument is looked at, and dash returns at the first
// spec. "" is the current job, "%", "%+" and "%%" are the same, "%-" is
// the previous one, and "%N" is job N; a bare number, command word or pid
// never matches, as dash reads only %specs ("fg 1" is "No such job: 1"
// even with job 1 running). A spec naming no job is "No such job: SPEC",
// an empty one with no jobs "No current job" (likewise %%-style with none
// or one job: "No previous job"), and one which does name a job is
// "job SPEC not created under job control", "(null)" for no spec, as
// nothing is ever stopped. Status is 2, as dash's is.
func (r *Runner) fgBgBuiltin(name string, args []string) exitStatus {
	jobs := r.jobList()
	spec := ""
	if len(args) > 0 {
		spec = args[0]
	}
	specName := spec
	if specName == "" {
		specName = "(null)"
	}
	var found bool
	switch spec {
	case "", "%", "%+", "%%":
		if len(jobs) == 0 {
			r.errf("%s: No current job\n", name)
			return exitStatus{code: 2}
		}
		found = true
	case "%-":
		if len(jobs) < 2 {
			r.errf("%s: No previous job\n", name)
			return exitStatus{code: 2}
		}
		found = true
	default:
		if rest, ok := strings.CutPrefix(spec, "%"); ok {
			if n, err := strconv.Atoi(rest); err == nil {
				found = slices.ContainsFunc(jobs, func(bg *bgProc) bool { return bg.num == n })
			}
		}
	}
	if !found {
		r.errf("%s: No such job: %s\n", name, spec)
		return exitStatus{code: 2}
	}
	r.errf("%s: job %s not created under job control\n", name, specName)
	return exitStatus{code: 2}
}

func (r *Runner) jobsBuiltin(args []string) exitStatus {
	// dash takes -l and -p only; -l adds the pid to each line.
	form, long := "", false
	fp := flagParser{remaining: args}
	for fp.more() {
		switch flag := fp.flag(); flag {
		case "-l":
			long = true
		case "-p":
			form = flag
		default:
			r.errf("jobs: Illegal option %s\n", flag)
			return exitStatus{code: 2}
		}
	}
	all := r.jobsTable()
	jobs, exit := all, exitStatus{}
	if specs := fp.args(); len(specs) > 0 {
		jobs, exit = r.findJobs("jobs", specs)
	}
	// dash lists jobs newest first, + on the newest and - on the next,
	// blank on the rest; -p lists the pids oldest first instead.
	remaining := jobs
	if form != "-p" {
		remaining = slices.Clone(jobs)
		slices.Reverse(remaining)
	}
	for i := 0; i < len(remaining); i++ {
		bg := remaining[i]
		done := isDone(bg.done)
		if form == "-p" {
			r.outf("%s\n", r.bgProcID(bg))
			continue // like Bash, this does not count as reporting the job
		}
		mark := " "
		switch i {
		case 0:
			mark = "+"
		case 1:
			mark = "-"
		}
		status := "Running"
		if done {
			switch code := bg.exit.code; {
			case code == 0:
				status = "Done"
			case validSignal(int(code) - 128):
				status = signalWord(int(code) - 128)
			default:
				status = fmt.Sprintf("Done(%d)", code)
			}
		}
		// dash prints "[N] + STATE" with no command text, padded to 33
		// columns; -l puts the pid between the marker and the state.
		line := fmt.Sprintf("[%d] %s ", bg.num, mark)
		if long {
			line += r.bgProcID(bg) + " "
		}
		r.outf("%-33s\n", line+status)
		bg.notified = true
		if done {
			// dash forgets a finished job once it has listed it, so the
			// remaining lines shift their + and - marks up.
			bg.hidden = true
			remaining = slices.Delete(remaining, i, i+1)
			i--
		}
	}
	return exit
}

func (r *Runner) disownBuiltin(args []string) exitStatus {
	all := false
	fp := flagParser{remaining: args}
	for fp.more() {
		switch flag := fp.flag(); flag {
		case "-a":
			all = true
		default:
			r.errf("disown: invalid option %q\n", flag)
			return exitStatus{code: 2}
		}
	}
	jobs, exit := r.jobList(), exitStatus{}
	if !all {
		specs := fp.args()
		if len(specs) == 0 {
			specs = []string{"%+"}
		}
		jobs, exit = r.findJobs("disown", specs)
	}
	for _, bg := range jobs {
		bg.hidden = true
	}
	return exit
}

// killBuiltin sends a signal to a pid or job, or lists the signals with -l,
// following dash, the reference sh, in its options and messages. Each option
// word is read letter by letter: -l lists, -s takes the rest of the word or
// the next argument as its sigspec, -n is an illegal option, and any other
// letter is a signal name or number (-TERM, -9), read with the rest of the
// word. A number or name read that way ends the options: every later
// argument is an operand, so `kill -9 -15 1` sends both signals. When -l is
// set, -s just gives its signal and -l names its first operand or every
// signal. An operand is walked in order: a %job naming no job is "No such
// job" (2), a non-number is "Illegal number" (2), and a pid which cannot be
// signalled is "No such process" (1), with the blank line dash prints after
// it; the first such failure ends the operand walk.
func (r *Runner) killBuiltin(args []string) exitStatus {
	sig := uint8(15) // TERM
	list, sigGiven := false, false
	// The options end at the first signal word without -l, or at --.
options:
	for len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		word := args[0][1:]
		args = args[1:]
		if word == "-" { // "--" ends the options
			break
		}
		// The letters of one word are read in order, each as if it had
		// been its own option, so -ll lists and -s9 is -s 9.
		for word != "" {
			letter := word[0]
			word = word[1:]
			switch letter {
			case 'l':
				list = true
			case 's', 'n':
				// dash knows -s only, and only with a signal: -n
				// is an illegal option, and a bare -s says so.
				if letter == 'n' {
					r.errf("kill: Illegal option -n\n")
					return exitStatus{code: 2}
				}
				var spec string
				if word != "" {
					spec, word = word, ""
				} else if len(args) > 0 {
					spec, args = args[0], args[1:]
				} else {
					r.errf("kill: No arg for -s option\n")
					return exitStatus{code: 2}
				}
				var ok bool
				if sig, ok = signalSpec(spec); !ok {
					r.errf("kill: invalid signal number or name: %s\n", spec)
					return exitStatus{code: 2}
				}
				sigGiven = true
			default:
				// Any other letter starts a signal name, as
				// -TERM, or a number, as -9; dash reads the rest
				// of the word with it. Once -l or -s has been
				// seen it is an illegal option instead.
				if list || sigGiven {
					r.errf("kill: Illegal option -%c\n", letter)
					return exitStatus{code: 2}
				}
				spec := string(letter) + word
				var ok bool
				if sig, ok = signalSpec(spec); !ok {
					r.errf("kill: Illegal option -%c\n", letter)
					return exitStatus{code: 2}
				}
				sigGiven = true
				word = ""
				break options
			}
		}
	}
	if list {
		// -l lists every signal, or names its first operand; the rest
		// are ignored, and -s with an operand is a usage error, as in
		// dash.
		switch {
		case sigGiven && len(args) > 0:
			return r.killUsage()
		case len(args) == 0:
			// Like sh: every signal in number order, named as
			// signalName names it, so an unnamed number prints as
			// itself.
			for n := 0; n <= rtMax; n++ {
				r.outf("%s\n", signalName(n))
			}
			return exitStatus{}
		}
		name, ok := listSignal(args[0])
		if !ok {
			if _, err := strconv.Atoi(args[0]); err != nil {
				r.errf("kill: Illegal number: %s\n", args[0])
			} else {
				r.errf("kill: invalid signal number or exit status: %s\n", args[0])
			}
			return exitStatus{code: 2}
		}
		r.outf("%s\n", name)
		return exitStatus{}
	}
	if len(args) == 0 {
		return r.killUsage()
	}
	self := os.Getpid()
	var exit exitStatus
	// killJob signals a background job of the shell. It is a goroutine,
	// not a process, so it is cancelled with the signal; $! names one by
	// its fake id, such as g1, which is no number, and %N by its number.
	// A finished job is gone: like dash, every signal to it, CHLD and -0
	// included, is a plain failure, as if its pid no longer existed.
	killJob := func(bg *bgProc) {
		switch {
		case isDone(bg.done):
			r.errf("kill: (%s) - No such process\n\n", r.bgProcID(bg))
			exit.code = 1
		case sig != 0 && sig != 17:
			// CHLD's default action is to ignore it; it never
			// ends a job.
			bg.cancel(killSignal(sig))
		}
	}
	for _, spec := range args {
		// Like dash, a negative operand is a process group, so the
		// number is read whole, but a word which is not a number is
		// reported without its leading -.
		n, err := strconv.Atoi(spec)
		if err == nil && n == self {
			r.killSelf(sig)
			continue
		}
		if strings.HasPrefix(spec, "%") {
			// Like dash: a %job naming no job is a usage error,
			// and the rest are not sent.
			bg, err := r.findJob(spec)
			if err != nil {
				r.errf("kill: %v\n", err)
				return exitStatus{code: 2}
			}
			killJob(bg)
			continue
		}
		if bg, _ := r.lookupBgProc(spec); bg != nil && !bg.procSubst {
			killJob(bg)
			continue
		}
		switch {
		case err != nil:
			r.errf("kill: Illegal number: %s\n", strings.TrimPrefix(spec, "-"))
			return exitStatus{code: 2}
		default:
			if err := r.signalProcess(n, sig); err != nil {
				r.errf("kill: %s\n\n", processErrText(err))
				exit.code = 1
			}
		}
	}
	return exit
}

// killUsage is kill's message for no operand or a bad -l combination. Like
// dash, only the first line carries the shell's error prefix.
func (r *Runner) killUsage() exitStatus {
	r.errf("kill: Usage: kill [-s sigspec | -signum | -sigspec] [pid | job]... or\n")
	fmt.Fprintf(r.stderr, "kill -l [exitstatus]\n")
	return exitStatus{code: 2}
}
