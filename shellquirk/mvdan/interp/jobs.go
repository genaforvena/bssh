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
// Nothing is ever stopped, so like a non-interactive Bash, fg and bg fail.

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

// listSignal is the sigspec kill -l takes: a signal number, or the 128+n
// form of a signal death, as sh accepts it. A name is not accepted, as in sh.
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

// killSignal is the cause with which the kill builtin cancels a job.
type killSignal uint8

func (s killSignal) Error() string {
	if name := signalName(int(s)); name != strconv.Itoa(int(s)) {
		return "SIG" + name
	}
	return "signal " + strconv.Itoa(int(s))
}

func parseSignal(s string) (uint8, bool) {
	if n, err := strconv.Atoi(s); err == nil {
		// 0 is the null signal, which only checks that a process exists.
		return uint8(n), n >= 0 && n <= rtMax
	}
	up := strings.TrimPrefix(strings.ToUpper(s), "SIG")
	if n := slices.Index(signalNames[:], up); n > 0 {
		return uint8(n), true
	}
	// The real-time signals are named around RTMIN and RTMAX, as kill -l
	// names them: RTMIN or RTMAX alone, else RTMIN+n or RTMAX-n.
	if rest, ok := strings.CutPrefix(up, "RTMIN"); ok {
		return rtSpec(rtMin, rest)
	}
	if rest, ok := strings.CutPrefix(up, "RTMAX"); ok {
		n, ok := rtOffset(rest)
		return uint8(rtMax - n), ok && n >= 0 && n <= rtMax-rtMin
	}
	return 0, false
}

// rtSpec parses the n of RTMIN+n, or RTMIN itself.
func rtSpec(base int, rest string) (uint8, bool) {
	n, ok := rtOffset(rest)
	return uint8(base + n), ok && base+n <= rtMax
}

// rtOffset parses "" as 0 and "+n" as n.
func rtOffset(rest string) (int, bool) {
	if rest == "" {
		return 0, true
	}
	digits, ok := strings.CutPrefix(rest, "+")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(digits)
	return n, err == nil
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

// findJob finds a job by a spec such as %1, %+, %-, or %prefix,
// or by what $! expanded to.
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
	default:
		for _, bg := range jobs {
			if strings.HasPrefix(jobText(bg), rest) {
				if match != nil {
					return nil, fmt.Errorf("%s: ambiguous job spec", rest)
				}
				match = bg
			}
		}
	}
	if match == nil {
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

func (r *Runner) jobsBuiltin(args []string) exitStatus {
	form := "" // like Bash, the last of -n and -p wins
	fp := flagParser{remaining: args}
	for fp.more() {
		switch flag := fp.flag(); flag {
		case "-n", "-p":
			form = flag
		default:
			r.errf("jobs: invalid option %q\n", flag)
			return exitStatus{code: 2}
		}
	}
	all := r.jobList()
	jobs, exit := all, exitStatus{}
	if specs := fp.args(); len(specs) > 0 {
		jobs, exit = r.findJobs("jobs", specs)
	}
	for _, bg := range jobs {
		done := isDone(bg.done)
		if form == "-p" {
			r.outf("%s\n", r.bgProcID(bg))
			continue // like Bash, this does not count as reporting the job
		}
		if form == "-n" && !done && bg.notified {
			continue
		}
		mark, status, suffix := " ", "Running", " &"
		if n := len(all); bg == all[n-1] {
			mark = "+"
		} else if n > 1 && bg == all[n-2] {
			mark = "-"
		}
		if done {
			suffix = ""
			switch code := bg.exit.code; {
			case code == 0:
				status = "Done"
			case validSignal(int(code) - 128):
				status = "Terminated"
			default:
				status = fmt.Sprintf("Exit %d", code)
			}
		}
		r.outf("[%d]%s  %-27s%s%s\n", bg.num, mark, status, jobText(bg), suffix)
		bg.notified = true
		if done {
			bg.hidden = true // like Bash, only report finished jobs once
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

func (r *Runner) killBuiltin(args []string) exitStatus {
	sig := uint8(15) // TERM
	if len(args) > 0 && len(args[0]) > 1 && args[0][0] == '-' {
		opt := args[0][1:]
		args = args[1:]
		switch opt {
		case "-":
			opt = "TERM"
		case "l", "L":
			if len(args) == 0 {
				// Like sh: the numbers in order, named as signalName names
				// them, so an unnamed number prints as itself.
				for n := 0; n <= rtMax; n++ {
					r.outf("%s\n", signalName(n))
				}
				return exitStatus{}
			}
			for _, arg := range args {
				name, ok := listSignal(arg)
				if !ok {
					r.errf("kill: invalid signal number or exit status: %s\n", arg)
					return exitStatus{code: 2}
				}
				r.outf("%s\n", name)
			}
			return exitStatus{}
		case "s", "n":
			if len(args) == 0 {
				r.errf("kill: -%s: option requires an argument\n", opt)
				return exitStatus{code: 2}
			}
			opt, args = args[0], args[1:]
		}
		var ok bool
		if sig, ok = parseSignal(opt); !ok {
			r.errf("kill: %s: invalid signal specification\n", opt)
			return exitStatus{code: 1}
		}
	}
	if len(args) == 0 {
		r.errf("kill: usage: kill [-s sigspec | -n signum | -sigspec] pid | jobspec ... or kill -l [sigspec]\n")
		return exitStatus{code: 2}
	}
	self := strconv.Itoa(os.Getpid())
	var exit exitStatus
	var specs []string
	for _, spec := range args {
		if spec == self {
			r.killSelf(sig)
		} else {
			specs = append(specs, spec)
		}
	}
	// Like dash, the reference sh: a job spec that names no job is reported
	// by name, and a %job one is a usage error with status 2, while a bare
	// pid is a plain failure with 1. Either way the command carries on.
	jobs, jobExit := r.findJobs("kill", specs)
	if jobExit.code != 0 {
		exit.code = jobExit.code
	}
	for _, bg := range jobs {
		switch {
		case !isDone(bg.done):
			// CHLD's default action is to ignore it; it never ends a job.
			if sig != 0 && sig != 17 {
				bg.cancel(killSignal(sig))
			}
		case sig == 0:
			r.errf("kill: (%s) - No such process\n", r.bgProcID(bg))
			exit.code = 1
		}
	}
	return exit
}
