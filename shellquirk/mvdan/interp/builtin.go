// Copyright (c) 2017, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

package interp

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"mvdan.cc/sh/v3/expand"
	"mvdan.cc/sh/v3/internal"
	"mvdan.cc/sh/v3/syntax"
)

// TODO: given the categories below, perhaps this should be more like:
//
//   func IsBuiltin(lang syntax.LangVariant, name string) bool
//
// or perhaps some API that also lets the user iterate through the builtins?
//
// Also, should we move this to the syntax package too?
// It's not a syntactical property strictly speaking,
// but it's also odd to require importing the interp package for it.

// IsBuiltin returns true if the given word is a POSIX Shell
// or Bash builtin.
func IsBuiltin(name string) bool {
	switch name {
	case
		// POSIX Shell regular built-ins, that is, the utilities which the shell
		// must provide as built-ins, from section 1.d obtained in September 2025 from:
		// https://pubs.opengroup.org/onlinepubs/9699919799/utilities/V3_chap02.html#tag_18_09_01_01
		"alias",
		"bg",
		"cd",
		"command",
		"false",
		"fc",
		"fg",
		"getopts",
		"hash",
		"jobs",
		"kill",
		"newgrp",
		"pwd",
		"read",
		"true",
		"umask",
		"unalias",
		"wait",

		// POSIX Shell special built-ins, obtained in September 2025 from:
		// https://pubs.opengroup.org/onlinepubs/9699919799/utilities/V3_chap02.html#tag_18_14
		"break",
		":",
		"continue",
		".",
		"eval",
		"exec",
		"exit",
		"export",   // NOTE: our parser treats this as a keyword
		"readonly", // NOTE: our parser treats this as a keyword
		"return",
		"set",
		"shift",
		"times",
		"trap",
		"unset",

		// Bash built-ins which are not present in POSIX, obtained in September 2025 from:
		// https://man.archlinux.org/man/bash.1.en#SHELL_BUILTIN_COMMANDS
		"source",
		"bind",
		"builtin",
		"caller",
		"compgen",
		"complete",
		"compopt",
		"declare", // NOTE: our parser treats this as a keyword
		"typeset", // NOTE: our parser treats this as a keyword
		"dirs",
		"disown",
		"enable",
		"history",
		"help",
		"let", // NOTE: our parser treats this as a keyword
		"local",
		"logout",
		"mapfile",
		"readarray",
		"popd",
		"pushd",
		"shopt",
		"suspend",
		"type",
		"ulimit",

		// POSIX utilities which the shell need not provide as built-ins,
		// so they are separate executables found via PATH, but which we
		// implement as built-ins just like Bash does. Obtained in September
		// 2025 from https://pubs.opengroup.org/onlinepubs/9699919799/utilities/contents.html
		"echo",
		"printf",
		"test",
		"[": // NOTE: an alias for "test", not documented separately
		return true
	}
	return false
}

// posixSpecialBuiltins are the ones POSIX calls special, listed by `enable -s`.
var posixSpecialBuiltins = []string{
	".", ":", "break", "continue", "eval", "exec", "exit", "export",
	"readonly", "return", "set", "shift", "source", "times", "trap", "unset",
}

// declBuiltins are parsed as declaration or let clauses rather than calls,
// so `enable -n` cannot turn them off.
var declBuiltins = []string{"declare", "export", "let", "local", "readonly", "typeset"}

// bashBuiltin reports whether bash has a builtin by this name, which `enable` lists.
// POSIX lists newgrp as a builtin, but bash leaves it to an external program.
func bashBuiltin(name string) bool {
	return IsBuiltin(name) && name != "newgrp"
}

// isBuiltin is like [IsBuiltin], but leaves out the builtins turned off
// by `enable -n`, which bash then looks up as external commands.
func (r *Runner) isBuiltin(name string) bool {
	return IsBuiltin(name) && !r.disabledBuiltins[name]
}

// commandDefaultBuiltin reports whether `command -p` may run name as a
// builtin: only those dash itself has. Alias is one too, but its name is
// expanded before command runs, so it never reaches this check.
func commandDefaultBuiltin(name string) bool {
	switch name {
	case ":", "true", "false", "echo", "printf", "test", "[", "pwd", "cd",
		"read", "set", "shift", "export", "readonly", "unset", "eval",
		"exec", "exit", "return", "trap", "times", "break", "continue",
		".", "getopts", "umask", "wait", "command", "type", "local", "jobs",
		"kill", "suspend", "ulimit", "alias", "unalias", "bg", "fg", "hash",
		"history":
		return true
	}
	return false
}

// atoi is like [strconv.ParseInt](s, 10, 64), but it ignores errors and trims whitespace.
func atoi(s string) int64 {
	s = strings.TrimSpace(s)
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// statusNumber parses the operand of exit or return, as sh (dash) does:
// an optional '+' and decimal digits, up to the int32 range. A '-' other than
// a lone zero ("-0", "-00"), a blank inside, or a value past 2147483647 is an
// "Illegal number"; the result wraps modulo 256, so exit 300 is 44. It used to
// take any strconv.Atoi form, so `exit -1` was 255 where dash is fatal.
func statusNumber(s string) (uint8, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	// dash rejects a negative status unless it is all zeros ("-0", "-00"),
	// which it reads as 0; a leading '+' is simply skipped.
	if s[0] == '-' {
		for _, c := range s[1:] {
			if c != '0' {
				return 0, false
			}
		}
		return 0, true
	}
	s = strings.TrimPrefix(s, "+")
	if s == "" {
		return 0, false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n > 2147483647 {
		return 0, false
	}
	return uint8(n), true
}

// waitNumber parses a wait pid operand as dash does: blanks around, one
// optional '+', then decimal digits in the int32 range. Anything else is an
// "Illegal number". Unlike [statusNumber] the value is a real pid, not a
// status, so it does not wrap to 8 bits: 300 is a pid, 2147483648 is not.
func waitNumber(s string) (int, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "+")
	if s == "" {
		return 0, false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n > 2147483647 {
		return 0, false
	}
	return int(n), true
}

type errBuiltinExitStatus exitStatus

func (e errBuiltinExitStatus) Error() string {
	return fmt.Sprintf("builtin exit status %d", e.code)
}

// Builtin allows [ExecHandlerFunc] implementations to execute any builtin,
// which can be useful for an exec handler to wrap or combine builtin calls.
//
// Note that a non-nil error may be returned in cases where the builtin
// alters the control flow of the runner, even if the builtin did not fail.
// For example, this is the case with `exit 0` or `return`.
func (hc HandlerContext) Builtin(ctx context.Context, args []string) error {
	if hc.kind != handlerKindExec {
		return fmt.Errorf("HandlerContext.Builtin can only be called via an ExecHandlerFunc")
	}
	exit := hc.runner.builtin(ctx, hc.Pos, args[0], args[1:])
	if exit != (exitStatus{}) {
		return errBuiltinExitStatus(exit)
	}
	return nil
}

func (r *Runner) builtin(ctx context.Context, pos syntax.Pos, name string, args []string) (exit exitStatus) {
	// A write error belongs to the builtin that made the write: dash
	// reports it and exits that builtin with 1, and a later builtin
	// starts clean.
	r.outErr = nil
	failf := func(code uint8, format string, args ...any) exitStatus {
		r.errf(format, args...)
		exit.code = code
		return exit
	}
	// fatal reports an error like that of an expansion, such as a limit.
	fatal := func(err error) exitStatus {
		r.expandErr(fmt.Errorf("%s: %w", name, err))
		return exit
	}
	// checkVar fails the builtin after a variable error, which is
	// already reported; see [Runner.varErr].
	checkVar := func(err error) {
		if err != nil {
			exit.code = 1
		}
	}
	// The builtin and command builtins jump back here to run another builtin,
	// as recursing could overflow the stack with a long chain of them.
dispatch:
	switch name {
	case ":", "true":
	case "false":
		exit.code = 1
	case "help":
		return r.runHelp(args)
	case "history":
		return r.historyBuiltin(args)
	case "jobs":
		return r.jobsBuiltin(args)
	case "kill":
		return r.killBuiltin(args)
	case "disown":
		return r.disownBuiltin(args)
	case "fg", "bg":
		return r.fgBgBuiltin(name, args)
	case "enable":
		return r.runEnable(args)
	case "times":
		// js/wasm has no per-process CPU accounting at all, so report zeros
		// in bash's format — shell user/sys, then children user/sys — rather
		// than fail.
		// TODO: report real times on platforms that can, via os/exec's
		// ProcessState or syscall.Getrusage. Not urgent; nothing depends on
		// the values being non-zero.
		r.out("0m0.000s 0m0.000s\n0m0.000s 0m0.000s\n")
	case "umask":
		symbolic := false
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-S":
				symbolic = true
			default:
				// dash takes -S only, not bash's -p.
				return failf(2, "umask: Illegal option %s\n", flag)
			}
		}
		if rest := fp.args(); len(rest) > 0 {
			mask, err := parseUmask(r.umask, rest[0])
			if err != nil {
				return failf(2, "umask: %v\n", err)
			}
			// The mask is inherited by the commands the shell starts,
			// as it is under sh and bash, not only the shell's own
			// redirections.
			setProcessUmask(r.umaskOnce, mask)
			r.umask = mask
			if symbolic {
				r.out(umaskString(mask) + "\n")
			}
			break
		}
		mode := fmt.Sprintf("%04o", r.umask)
		if symbolic {
			mode = umaskString(r.umask)
		}
		r.out(mode + "\n")
	case "ulimit":
		return r.ulimitBuiltin(args)
	case "exit":
		// Like sh (dash, ash): with several operands only the first is
		// read, as with one: a number is the status, a bad one is
		// "Illegal number" and fatal (2), and the rest is ignored.
		// bash instead refuses more than one ("too many arguments"),
		// which bssh used to follow with status 1.
		if len(args) > 0 {
			n, ok := statusNumber(args[0])
			if !ok {
				return failf(2, "exit: Illegal number: %s\n", args[0])
			}
			exit.code = n
		} else {
			exit = r.lastExit
		}
		exit.exiting = true
		exit.shellExiting = !r.inSubshell
		if r.handlingTrap {
			// In a trap body, exit ends the body and its status wins over
			// the shell's own, EXIT trap included (dash): trapCallback
			// keeps it. The rest of the body must not run.
			r.trapStop = true
		}
	case "set":
		rest, monitor, hasMonitor, loneDash := monitorArg(args)
		// A bare `set` lists the variables and functions (dash does, and
		// the listing can be re-read with `.`); `set -` lists nothing.
		// Any other argument sets options or the parameters.
		if len(rest) == 0 && !hasMonitor && !loneDash {
			r.listSet()
			return exit
		}
		if err := Params(rest...)(r); err != nil {
			return failf(2, "set: %v\n", err)
		}
		if hasMonitor {
			r.SetMonitor(monitor)
		}
		r.updateExpandOpts()
	case "shift":
		// Like dash, the reference sh: only the first operand is the
		// count (the rest are ignored, so `shift 1 2` shifts by 1), it
		// may have spaces around a decimal number, and a value outside
		// int32 is an illegal number. A negative count is illegal too,
		// and one past the last parameter is "can't shift that many":
		// both are fatal, status 2, leaving the parameters alone. The
		// operand is echoed as typed, spaces included.
		n := int64(1)
		if len(args) > 0 {
			n2, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 32)
			if err != nil || n2 < 0 {
				return failf(2, "shift: Illegal number: %s\n", args[0])
			}
			n = n2
		}
		if n > int64(len(r.Params)) {
			return failf(2, "shift: can't shift that many\n")
		}
		r.Params = r.Params[n:]
		// Like dash, shift restarts the getopts scan.
		r.optState = getopts{optind: 1, optoff: -1}
	case "unset":
		// dash reads a single option string: -v unsets variables, -f
		// functions, and the last one given wins (`unset -v -f x` unsets
		// the function x). It has no -n, and a name without a variable or
		// function is no error.
		vars := true
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-v":
				vars = true
			case "-f":
				vars = false
			default:
				// Fatal, as a special builtin's option error is.
				r.errf("unset: Illegal option %s\n", flag)
				return exitStatus{code: 2}
			}
		}
		funcs := !vars
		nameref := false

		for _, arg := range fp.args() {
			if vars && !nameref && !validUnsetName(arg) {
				// dash checks every unset argument, declared or not,
				// before any array subscript: `unset 'x[0]'` is a bad
				// name too. It is the special builtin's fatal error.
				exit.code = r.invalidIdent(name, arg)
			} else if vars && nameref {
				// Like Bash, -n only unsets namerefs themselves,
				// but a readonly variable is still an error.
				if vr := r.lookupVar(arg); vr.Kind == expand.NameRef || vr.ReadOnly {
					checkVar(r.varErr(r.writeEnv.unset(arg)))
				}
			} else if name, sub, ok := cutElemSubscript(arg); vars && ok {
				checkVar(r.unsetElem(name, sub))
				if r.stop(ctx) {
					break // an error in the subscript
				}
			} else if vars && r.lookupVar(arg).Declared() {
				name, vr := r.resolveName(arg)
				if name == "OPTIND" && !vr.ReadOnly {
					// dash unsets OPTIND through its getoptsreset hook,
					// which rejects an empty value: the variable stays,
					// and the rest of the line is abandoned, as for any
					// fatal OPTIND error.
					r.errf("unset: Illegal number: \n")
					exit.discard()
					exit.code = 2
				} else if err := r.writeEnv.unset(name); err != nil && errors.Is(err, errReadOnly) {
					// Like dash, unset names itself, and the error is the
					// special builtin's: fatal in a script, status 2.
					r.errf("unset: %v\n", err)
					exit.code = 2
				} else {
					checkVar(err)
				}
			} else if _, ok := r.Funcs[arg]; ok && funcs {
				r.unshareFuncs()
				delete(r.Funcs, arg)
			}
		}
	case "echo":
		newline, doExpand := true, false
		for len(args) > 0 {
			// Like Bash, an argument is only parsed as flags if all of them are valid.
			flags, ok := strings.CutPrefix(args[0], "-")
			if !ok || flags == "" || strings.Trim(flags, "neE") != "" {
				break
			}
			for _, flag := range flags {
				switch flag {
				case 'n':
					newline = false
				case 'e':
					doExpand = true
				case 'E':
					doExpand = false
				}
			}
			args = args[1:]
		}
		if doExpand {
			// One format for all arguments, so that \c stops all output.
			format := strings.TrimSuffix(strings.Repeat("%b ", len(args)), " ")
			if newline {
				format += "\n"
			}
			s, _, err := expand.Format(r.ecfg, format, args)
			if err != nil {
				return fatal(err) // the output is too large
			}
			r.out(s)
			break
		}
		for i, arg := range args {
			if i > 0 {
				r.out(" ")
			}
			r.out(arg)
		}
		if newline {
			r.out("\n")
		}
	case "printf":
		// -- ends the options: the next word is the format, even when it
		// starts with a dash.
		if len(args) > 0 && args[0] == "--" {
			args = args[1:]
		}
		if len(args) == 0 {
			return failf(2, "printf: usage: printf format [arg ...]\n")
		}
		format, args := args[0], args[1:]
		var bad error
		for {
			s, n, err := expand.Format(r.ecfg, format, args)
			if _, ok := errors.AsType[internal.FatalError](err); ok {
				return fatal(err)
			}
			r.out(s)
			args = args[n:]
			// A bad format ends printf at once, with exit 2: sh does not
			// run it again. A bad argument keeps going: sh prints every
			// pass and exits 1 at the end.
			if expand.IsBadFormat(err) {
				return failf(2, "%v\n", err)
			}
			if err != nil && bad == nil {
				bad = err
			}
			if n == 0 || len(args) == 0 {
				break
			}
		}
		if bad != nil {
			return failf(1, "%v\n", bad)
		}
	case "break", "continue":
		enclosing := &r.breakEnclosing
		if name == "continue" {
			enclosing = &r.contnEnclosing
		}
		// Like dash, only the first operand is the count (break 1 2
		// breaks once), a count below 1 is an Illegal number, and the
		// operand is echoed as typed. An Illegal number is fatal (2)
		// even outside a loop; a valid count outside a loop does
		// nothing, silently. A count past the loops enclosing it just
		// leaves them all.
		n := int64(1)
		if len(args) > 0 {
			n2, err := strconv.ParseInt(strings.TrimSpace(args[0]), 10, 32)
			if err != nil || n2 < 1 {
				return failf(2, "%s: Illegal number: %s\n", name, args[0])
			}
			n = n2
		}
		if r.inLoop {
			*enclosing = int(n)
		}
	case "pwd":
		evalSymlinks := false
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-L":
				evalSymlinks = false
			case "-P":
				evalSymlinks = true
			default:
				// dash: "pwd: Illegal option -x", status 2, not fatal.
				return failf(2, "pwd: Illegal option %s\n", flag)
			}
		}
		// Like dash, an operand is ignored: pwd only takes options.
		pwd := r.envGet("PWD")
		if evalSymlinks {
			var err error
			pwd, err = filepath.EvalSymlinks(pwd)
			if err != nil {
				exit.fatal(err) // perhaps overly dramatic?
				return exit
			}
		}
		r.outf("%s\n", pwd)
	case "cd":
		evalSymlinks := false
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-L":
				evalSymlinks = false
			case "-P":
				evalSymlinks = true
			default:
				// dash: "cd: Illegal option -x", status 2, not fatal.
				return failf(2, "cd: Illegal option %s\n", flag)
			}
		}
		// Like dash, only the first operand is used; later ones are
		// ignored. With no operand (or an empty one) the path is HOME, and
		// when HOME is unset or empty it is still searched in CDPATH.
		path := r.envGet("HOME")
		if operands := fp.args(); len(operands) > 0 {
			path = operands[0]
		}
		// replicate the commonly implemented behavior of `cd -`
		// ref: https://www.man7.org/linux/man-pages/man1/cd.1p.html#OPERANDS
		// dash treats an unset OLDPWD like the current directory and
		// never fails `cd -` on it alone.
		if path == "-" {
			path = r.envGet("OLDPWD")
			if path == "" {
				path = r.envGet("PWD")
				if path == "" {
					path = r.Dir
				}
			}
			r.outf("%s\n", path)
		} else if searched, ok := r.cdpathSearch(ctx, path); ok {
			path = searched
		}
		if path == "" {
			// No HOME and no CDPATH hit: dash stays put, status 0.
			break
		}
		exit.code = r.changeDirTo(ctx, "cd", path, evalSymlinks)
	case "wait":
		fp := flagParser{remaining: args}
		if fp.more() {
			// dash takes no option to wait, not even -n or -p.
			return failf(2, "wait: Illegal option %s\n", fp.flag())
		}
		// `--` ends the options: what follows is an operand list, and a bare
		// `wait --` waits for every job like a bare wait (dash 0.5.12).
		args = fp.args()
		if len(args) == 0 {
			// Note that "wait" without arguments always returns exit status zero.
			// Like dash, a job it collects stays listed once as Done: the
			// job is marked waited, not hidden, and the next listing drops it.
			for i := range r.bgProcs {
				if bg := &r.bgProcs[i]; !bg.hidden {
					if !waitDone(ctx, bg.done, &exit) {
						return exit
					}
					bg.waited = true
				}
			}
			for _, done := range r.pipeProcSubsts {
				if !waitDone(ctx, done, &exit) {
					return exit
				}
			}
			r.pipeProcSubsts = nil
			r.pollChld(ctx)
			break
		}
		for _, arg := range args {
			var bg *bgProc
			if strings.HasPrefix(arg, "%") {
				var err error
				if bg, err = r.findJob(arg); err != nil {
					// Like sh: a %job that names no job is a usage error, and
					// the remaining arguments are not waited for, as dash
					// stops at the bad job.
					r.errf("wait: %v\n", err)
					exit.code = 2
					break
				}
			} else if bg, _ = r.lookupBgProc(arg); bg == nil {
				// dash reads a pid operand as a number first: blanks, one
				// optional '+', then decimal digits in int32 range. Anything
				// else is "Illegal number", status 2, and the rest of the
				// list is not waited for. A word bssh itself printed as $!
				// (a job id such as g2 when the member has no real pid) is a
				// job, not a number.
				num, ok := waitNumber(arg)
				if !ok {
					r.errf("wait: Illegal number: %s\n", arg)
					exit.code = 2
					break
				}
				if bg, _ = r.lookupBgProc(strconv.Itoa(num)); bg == nil {
					// A numeric pid that is not a child is silent, as in dash;
					// 127 stays unless a job was waited for.
					exit.code = 127
					continue
				}
			}
			if !waitDone(ctx, bg.done, &exit) {
				return exit
			}
			exit = *bg.exit
			// A waited job keeps its status for `wait $!` again, but sh
			// drops it from the job table: its number is free for reuse.
			bg.waited = true
			r.pollChld(ctx)
		}
	case "builtin":
		if len(args) < 1 {
			break
		}
		if !r.isBuiltin(args[0]) {
			exit.code = 1
			return exit
		}
		name, args = args[0], args[1:]
		goto dispatch
	case "type":
		// dash has no type options: every word, even -p or -9, is a name
		// to describe, and a name it does not know is "not found" on
		// stdout with status 127, while the rest are still described.
		// bash would read -p/-t/-P and reject the others instead.
		anyNotFound := false
		for _, arg := range args {
			if syntax.IsKeyword(arg) {
				r.outf("%s is a shell keyword\n", arg)
				continue
			}
			als, isAlias := r.alias[arg]
			isAlias = isAlias && r.opts[optExpandAliases]
			if isAlias {
				r.outf("%s is an alias for %s\n", arg, als)
				continue
			}
			if _, ok := r.Funcs[arg]; ok {
				r.outf("%s is a shell function\n", arg)
				continue
			}
			if r.isBuiltin(arg) {
				if slices.Contains(posixSpecialBuiltins, arg) {
					r.outf("%s is a special shell builtin\n", arg)
				} else {
					r.outf("%s is a shell builtin\n", arg)
				}
				continue
			}
			// The first lookup describes the path; it remembers it for
			// the next one, which dash then calls a tracked alias.
			_, remembered := r.cmdPaths[arg]
			if path, err := r.lookPath(arg); err == nil {
				if remembered {
					r.outf("%s is a tracked alias for %s\n", arg, path)
				} else {
					r.outf("%s is %s\n", arg, path)
				}
				continue
			}
			r.outf("%s: not found\n", arg)
			anyNotFound = true
		}
		if anyNotFound {
			exit.code = 127
		}
	case "hash":
		// dash has no -t/-p: -r clears the table, a bare hash lists it
		// sorted by name, and a name it does not know is "not found"
		// with status 1, continuing with the rest.
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-r":
				clear(r.cmdPaths)
			default:
				r.errf("hash: Illegal option %s\n", flag)
				exit.code = 2
				return exit
			}
		}
		names := fp.args()
		if len(names) == 0 {
			keys := slices.Sorted(maps.Keys(r.cmdPaths))
			for _, name := range keys {
				r.outf("%s\n", r.cmdPaths[name])
			}
			break
		}
		for _, arg := range names {
			if _, ok := r.Funcs[arg]; ok || r.isBuiltin(arg) {
				continue
			}
			if _, err := r.lookPath(arg); err == nil {
				continue
			}
			r.errf("hash: %s: not found\n", arg)
			exit.code = 1
		}
	case "eval":
		src := strings.Join(args, " ")
		p := syntax.NewParser()
		file, err := p.Parse(strings.NewReader(src), "")
		if err != nil {
			// dash words an eval parse error with no column, and
			// names the line inside the eval string where it
			// failed: `FILE: LINE: eval: Syntax error: ...`.
			var perr syntax.ParseError
			if errors.As(err, &perr) {
				r.curLine = perr.Pos.Line()
			}
			exit = failf(2, "eval: %s\n", parseErrorText(err))
			// A parse error is a special builtin's error: fatal in a
			// non-interactive shell. Like dash, keep it at 2.
			r.specialErr(name, 2)
			return exit
		}
		if !r.enterCall(name, &r.evalDepth) {
			return r.exit
		}
		r.scriptStmts(ctx, file.Stmts)
		r.evalDepth--
		exit = r.exit
	case "source", ".":
		if len(args) < 1 {
			exit = failf(2, "%v: source: need filename\n", pos)
			r.specialErr(name, exit.code)
			return exit
		}
		path, err := scriptFromPathDir(r.Dir, r.writeEnv, args[0])
		if err != nil {
			// If the script was not found in PATH or there was any error, pass
			// the source path to the open handler so it has a chance to look
			// at files it manages (eg: virtual filesystem), and also allow
			// it to look for the sourced script in the current directory.
			path = args[0]
		}
		// dash opens a directory successfully and then ignores the read
		// error: `. DIR` runs nothing, prints nothing and succeeds, for a
		// path with a slash and for a bare name that names a directory.
		// Parsing it instead would report "read DIR: is a directory".
		if st, serr := os.Stat(path); serr == nil && st.IsDir() {
			return exit
		}
		f, err := r.open(ctx, path, os.O_RDONLY, 0, false)
		if err != nil {
			// Like sh, a dot that cannot open its file is status 2, and
			// names the file with the builtin the user typed: dash says
			// ".: cannot open FILE: No such file", ".: cannot open FILE:
			// Permission denied", and ".: NAME: not found" when NAME has
			// no slash and is searched in PATH. A PathError carries Go's
			// own reason text; dashOpenError words it as dash does.
			var pe *os.PathError
			switch {
			case errors.Is(err, fs.ErrNotExist) && !strings.ContainsRune(args[0], '/'):
				exit = failf(2, "%s: %s: not found\n", name, args[0])
			case errors.As(err, &pe):
				exit = failf(2, "%s: %s\n", name, dashOpenError(pe, true))
			default:
				exit = failf(2, "%s: %v\n", name, err)
			}
			r.specialErr(name, exit.code)
			return exit
		}
		defer f.Close()
		p := syntax.NewParser()
		file, err := p.Parse(f, path)
		if err != nil {
			// dash names the sourced file, not the builtin, with no
			// position: `OUTER: LINE: INCLUDED: Syntax error: ...`,
			// exit 2 (the outer line number can differ, see the
			// known-divergence README).
			exit = failf(2, "%s: %s\n", path, parseErrorText(err))
			r.specialErr(name, exit.code)
			return exit
		}

		if !r.enterCall(name, &r.callDepth) {
			return r.exit
		}

		// Keep the current versions of some fields we might modify.
		oldParams := r.Params
		oldSourceSetParams := r.sourceSetParams
		oldInSource := r.inSource

		// If we run "source file args...", set said args as parameters.
		// Otherwise, keep the current parameters.
		sourceArgs := len(args[1:]) > 0
		if sourceArgs {
			r.Params = args[1:]
			r.sourceSetParams = false
		}
		// We want to track if the sourced file explicitly sets the
		// parameters.
		r.sourceSetParams = false
		r.inSource = true // know that we're inside a sourced script.
		r.scriptStmts(ctx, file.Stmts)

		// If we modified the parameters and the sourced file didn't
		// explicitly set them, we restore the old ones.
		if sourceArgs && !r.sourceSetParams {
			r.Params = oldParams
		}
		r.sourceSetParams = oldSourceSetParams
		r.inSource = oldInSource
		r.callDepth--

		exit = r.exit
		exit.sourced = exit.returning
		exit.returning = false
	case "[", "test":
		// dash names the builtin itself in an error, "[: ARG: unexpected
		// operator" or "[: Illegal number: ARG", not the statement's
		// position, as it does for others.
		cmd := name
		r.testNumName = cmd
		if name == "[" {
			if len(args) == 0 || args[len(args)-1] != "]" {
				return failf(2, "[: missing ]\n")
			}
			args = args[:len(args)-1]
		}
		// One argument is a plain test of it, not an expression: dash
		// never looks for a unary operator here, so [ \( ] and [ \) ] are
		// true (a non-empty word), and [ "" ] is false. Going through
		// the expression parser made ( and ) errors.
		if len(args) == 1 {
			exit.oneIf(args[0] == "")
			return exit
		}
		// Two arguments, as dash 0.5.12 reads them (its testcmd falls through
		// to t_lex/primary): [ ! W ] is W empty; [ OP W ] with a unary OP is
		// that test of W; with a word left over, the first word is named in
		// "unexpected operator", and a second word that is a binary operator
		// (but not -a/-o) is "OP: argument expected". -a/-o are operators
		// here, never unary tests, so [ a -a ] is a AND (missing), rc 1, and
		// [ a -o ] is a OR (missing), rc 0. A leading "(" is not read here
		// at all: dash's primary wants the closing ")" ([ ( a ] is "closing
		// paren expected"), and [ ( ) ] is a false test, rc 1.
		if len(args) == 2 && args[0] != "(" {
			a, b := args[0], args[1]
			if a == "!" {
				exit.oneIf(b != "")
				return exit
			}
			if a != "-a" && a != "-o" {
				if op := testUnaryOp(a); op != illegalTok {
					exit.oneIf(!r.unTest(ctx, op, b))
					return exit
				}
			}
			if b != "-a" && b != "-o" && testBinaryOp(b) != illegalTok {
				return failf(2, "%s: %s: argument expected\n", cmd, b)
			}
			switch b {
			case "-a":
				exit.oneIf(true)
				return exit
			case "-o":
				exit.oneIf(a == "")
				return exit
			}
			if a == "" {
				// dash names the word, and an empty word has no
				// name: [ "" a ] is "[: unexpected operator".
				return failf(2, "%s: unexpected operator\n", cmd)
			}
			return failf(2, "%s: %s: unexpected operator\n", cmd, a)
		}
		parseErr := false
		p := testParser{
			args: args,
			err: func(err error) {
				// The name is the builtin, as in dash; errf keeps the
				// script's "name: line:" in front of it.
				r.errf("%s: %v\n", cmd, err)
				parseErr = true
			},
		}
		expr := p.classicTest()
		if parseErr {
			exit.code = 2
			return exit
		}
		exit.oneIf(r.bashTest(ctx, expr, true) == "")
	case "exec":
		// TODO: Consider unix.Exec, i.e. actually replacing
		// the process. It's in theory what a shell should do,
		// but in practice it would kill the entire Go process
		// and it's not available on Windows.
		if len(args) == 0 {
			r.keepRedirs = true
			break
		}
		r.exit.exiting = true
		r.exec(ctx, pos, args)
		exit = r.exit
	case "command":
		// -v and -V describe each argument; -V says what it is, -v only
		// where it is. Like sh, the first argument which is not found ends
		// the loop with its status. -p runs (or describes) the command as
		// if the system's default path were PATH: dash still finds its
		// own builtins there (echo, printf, true) but not a function.
		show, verbose, useDefPath := false, false, false
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-v":
				show = true
			case "-V":
				show, verbose = true, true
			case "-p":
				useDefPath = true
			default:
				return failf(2, "command: Illegal option %s\n", flag)
			}
		}
		args = fp.args()
		if len(args) == 0 {
			break
		}
		env := expand.Environ(r.writeEnv)
		if useDefPath {
			// As if the default path were PATH. A function is not a
			// command then: dash runs the program of that name, or fails.
			env = commandPath(r.writeEnv, DefPath)
			if !show {
				if r.isBuiltin(args[0]) && commandDefaultBuiltin(args[0]) {
					name, args = args[0], args[1:]
					goto dispatch
				}
				r.execEnv(ctx, pos, env, args)
				exit = r.exit
				return exit
			}
		} else if !show {
			if r.isBuiltin(args[0]) {
				name, args = args[0], args[1:]
				goto dispatch
			}
			r.exec(ctx, pos, args)
			exit = r.exit
			return exit
		}
		// As sh (dash) does, only the first name is described: a keyword,
		// function or builtin is named and the rest are ignored, and a
		// missing name ends with 127. bash describes every name instead.
		// -V says when a builtin is special.
		for _, arg := range args[:1] {
			if syntax.IsKeyword(arg) {
				if verbose {
					r.outf("%s is a shell keyword\n", arg)
				} else {
					r.outf("%s\n", arg)
				}
				continue
			}
			if !useDefPath && r.Funcs[arg] != nil {
				if verbose {
					r.outf("%s is a shell function\n", arg)
				} else {
					r.outf("%s\n", arg)
				}
				continue
			}
			if r.isBuiltin(arg) {
				if verbose {
					if slices.Contains(posixSpecialBuiltins, arg) {
						r.outf("%s is a special shell builtin\n", arg)
					} else {
						r.outf("%s is a shell builtin\n", arg)
					}
				} else {
					r.outf("%s\n", arg)
				}
				continue
			}
			// With the default path the table does not apply: the
			// lookup is of another PATH, not the shell's.
			_, remembered := r.cmdPaths[arg]
			path, err := r.lookPathEnv(arg, env)
			if err != nil {
				// -v is silent about a miss, as dash is; -V names it.
				if verbose {
					r.outf("%s: not found\n", arg)
				}
				exit.code = 127
				return exit
			}
			switch {
			case !verbose:
				r.outf("%s\n", path)
			case remembered:
				r.outf("%s is a tracked alias for %s\n", arg, path)
			default:
				r.outf("%s is %s\n", arg, path)
			}
		}
	case "dirs":
		r.printDirs()
	case "pushd":
		change := true
		if len(args) > 0 && args[0] == "-n" {
			change = false
			args = args[1:]
		}
		swap := func() string {
			oldtop := r.dirStack[len(r.dirStack)-1]
			top := r.dirStack[len(r.dirStack)-2]
			r.dirStack[len(r.dirStack)-1] = top
			r.dirStack[len(r.dirStack)-2] = oldtop
			return top
		}
		switch len(args) {
		case 0:
			if !change {
				break
			}
			if len(r.dirStack) < 2 {
				return failf(1, "pushd: no other directory\n")
			}
			newtop := swap()
			if code := r.changeDir(ctx, "pushd", newtop); code != 0 {
				exit.code = code
				return exit
			}
			r.printDirs()
		case 1:
			if change {
				r.dirStack = append(r.dirStack, r.Dir)
				if code := r.changeDir(ctx, "pushd", args[0]); code != 0 {
					r.dirStack = r.dirStack[:len(r.dirStack)-1]
					exit.code = code
					return exit
				}
			} else {
				r.dirStack = append(r.dirStack, args[0])
				swap()
			}
			r.printDirs()
		default:
			return failf(2, "pushd: too many arguments\n")
		}
	case "popd":
		change := true
		if len(args) > 0 && args[0] == "-n" {
			change = false
			args = args[1:]
		}
		switch len(args) {
		case 0:
			if len(r.dirStack) < 2 {
				return failf(1, "popd: directory stack empty\n")
			}
			oldtop := r.dirStack[len(r.dirStack)-1]
			r.dirStack = r.dirStack[:len(r.dirStack)-1]
			if change {
				newtop := r.dirStack[len(r.dirStack)-1]
				if code := r.changeDir(ctx, "popd", newtop); code != 0 {
					exit.code = code
					return exit
				}
			} else {
				r.dirStack[len(r.dirStack)-1] = oldtop
			}
			r.printDirs()
		default:
			return failf(2, "popd: invalid argument\n")
		}
	case "return":
		// Outside a function or a sourced file, return ends the script with
		// the status, as dash does (POSIX leaves it unspecified, and bash
		// --posix reports an error instead). The argument checks are the
		// same as inside one: a bad count is still "Illegal number", and a
		// second operand is ignored, as dash ignores it.
		switch len(args) {
		case 0:
			// A bare return keeps the status of the last command, as in
			// sh (dash, bash --posix, ash); it used to return 0.
			exit = r.lastExit
		case 1:
			n, ok := statusNumber(args[0])
			if !ok {
				return failf(2, "return: Illegal number: %s\n", args[0])
			}
			exit.code = n
		default:
			// dash reads only the first operand, in a function too:
			// `return 3 4` is 3.
			n, ok := statusNumber(args[0])
			if !ok {
				return failf(2, "return: Illegal number: %s\n", args[0])
			}
			exit.code = n
		}
		if r.handlingTrap && !r.inFunc && !r.inSource {
			// A return in a trap body, not in a function or sourced
			// file the trap calls: the body ends, and the status is
			// handled as the trap's (see trapCallback).
			exit.returning = true
			exit.trapReturn = true
			r.trapStop = true
			return exit
		}
		if !r.inFunc && !r.inSource {
			exit.exiting = true
			return exit
		}
		exit.returning = true
	case "read":
		// dash, the reference sh, takes only -r, and -p names a prompt
		// that is used only when a person is at the terminal. Any other
		// option is Illegal, and the loop stops at the first operand.
		raw, prompt := false, ""
		fp := flagParser{remaining: args}
		for fp.more() {
			flag := fp.flag()
			switch flag {
			case "-r":
				raw = true
			case "-p":
				value, ok := fp.optValue()
				if !ok {
					return failf(2, "read: No arg for -p option\n")
				}
				prompt = value
			default:
				return failf(2, "read: Illegal option %s\n", flag)
			}
		}

		args := fp.args()
		if prompt != "" && len(args) == 0 {
			return failf(2, "read: arg count\n")
		}
		for _, arg := range args {
			if !syntax.ValidName(arg) {
				exit.code = r.invalidIdent(name, arg)
				return exit
			}
		}

		// Like sh, the prompt is only for a person at a terminal; a script
		// or a pipe gets the value alone.
		if prompt != "" {
			if _, terminal := stdinTerminal(r.stdin); terminal {
				r.out(prompt)
			}
		}

		line, err := r.readLine(ctx, raw, int('\n'), -1)
		if err == errReadTooLarge {
			return fatal(err)
		}
		var values []string
		if len(args) == 0 {
			// Bare "read" assigns the whole input without any field
			// splitting, only discarding backslash escapes unless raw.
			val := string(line)
			if !raw {
				var sb strings.Builder
				esc := false
				for i := range len(val) {
					if val[i] == '\\' && !esc {
						esc = true
						continue
					}
					sb.WriteByte(val[i])
					esc = false
				}
				val = sb.String()
			}
			values = []string{val}
		} else {
			values = expand.ReadFields(r.ecfg, string(line), len(args), raw)
		}
		if len(args) == 0 {
			checkVar(r.setVarString(shellReplyVar, values[0]))
		} else {
			for i, name := range args {
				val := ""
				if i < len(values) {
					val = values[i]
				}
				if err := r.assignString(name, val); err != nil {
					// Like dash, read names itself and keeps 2 for a
					// read-only variable; the other names are still read.
					r.errf("read: %v\n", err)
					exit.code = 2
				}
			}
		}

		// We can get data back from readLine and an error at the same time, so
		// check err after we process the data. Like dash, a read-only
		// variable's error (status 2) wins over the end of input.
		if err != nil && exit.code == 0 {
			exit.code = 1
			return exit
		}

	case "getopts":
		if len(args) < 2 {
			return failf(2, "getopts: Usage: getopts optstring var [arg...]\n")
		}
		optstr := args[0]
		varName := args[1]
		if !syntax.ValidName(varName) {
			exit.code = r.invalidIdent(name, varName)
			return exit
		}
		words := args[2:]
		if len(words) == 0 {
			words = r.Params
		}
		// Like dash, an OPTIND past the last word means the words changed
		// under the scan: start over.
		if uint(r.optState.optind) > uint(len(words)+1) {
			r.optState = getopts{optind: 1, optoff: -1}
		}
		diagnostics := !strings.HasPrefix(optstr, ":")

		opt, optarg, hasArg, reason, done := r.optState.next(optstr, words)

		r.delVar("OPTARG")
		switch reason {
		case getoptsIllegal:
			// dash names the option itself, without a "$0: LINE: "
			// prefix and without bash's "getopts:" word: `Illegal option
			// -x`. It leaves OPTARG unset and the status 0.
			if diagnostics {
				fmt.Fprintf(r.stderr, "Illegal option -%s\n", optarg)
			}
		case getoptsMissing:
			// A missing argument is dash's `No arg for -b option`, with
			// $name ? and no OPTARG, not bash's `option requires an
			// argument -- "b"`. dash keeps status 0 for this call.
			if diagnostics {
				fmt.Fprintf(r.stderr, "No arg for -%s option\n", optarg)
			}
		}
		if err := r.setVarString(varName, string(opt)); err != nil {
			exit.code = 2
			return exit
		}
		if hasArg {
			r.setVarString("OPTARG", optarg)
		}
		// Like dash, every call writes OPTIND, even when the scan did not
		// move (the value is dash's index of the next word). dash writes it
		// with VNOFUNC, so the write does not reset the scan; the hook in
		// setVarIn does, so restore the scan state afterwards.
		state := r.optState
		r.setVarString("OPTIND", strconv.Itoa(state.optind))
		r.optState = state
		exit.oneIf(done)

	case "shopt":
		mode := ""
		quiet := false
		posixOpts := false
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-s", "-u":
				mode = flag
			case "-o":
				posixOpts = true
			case "-q":
				quiet = true
			case "-p":
				return failf(2, "shopt: unsupported option %q\n", flag)
			default:
				return failf(2, "shopt: invalid option %q\n", flag)
			}
		}
		args := fp.args()
		if len(args) == 0 {
			if quiet {
				// Querying with no names is a no-op, like in Bash.
				break
			}
			if posixOpts {
				for i, opt := range &posixOptsTable {
					r.printOptLine(opt.name, r.opts[i], true)
				}
			} else {
				for i, opt := range bashOptsTable {
					r.printOptLine(opt.name, r.opts[len(posixOptsTable)+i], opt.supported)
				}
			}
			break
		}
		allSet := true
		for _, arg := range args {
			opt, supported := (*bool)(nil), true
			if posixOpts {
				opt = r.posixOptByName(arg)
			} else {
				opt, supported = r.bashOptByName(arg)
			}
			if opt == nil {
				return failf(1, "shopt: invalid option name %q\n", arg)
			}

			switch mode {
			case "-s", "-u":
				if !supported {
					return failf(1, "shopt: unsupported option %q\n", arg)
				}
				*opt = mode == "-s"
			default: // ""
				if quiet {
					// Query the option's current state without printing;
					// the exit status below is 0 if all are set, 1 otherwise.
					if !*opt {
						allSet = false
					}
				} else {
					r.printOptLine(arg, *opt, supported)
				}
			}
		}
		exit.oneIf(quiet && mode == "" && !allSet)
		r.updateExpandOpts()

	case "alias":
		// dash prints no "alias " here, unlike bash: `ll='ls -l'`, and a
		// missing name is `alias: NAME not found` with no line prefix.
		show := func(name string, als alias) {
			r.outf("%s='%s'\n", name, als)
		}

		if len(args) == 0 {
			for name, als := range r.alias {
				show(name, als)
			}
		}
	argsLoop:
		for _, arg := range args {
			name, src, ok := strings.Cut(arg, "=")
			if !ok {
				als, ok := r.alias[name]
				if !ok {
					fmt.Fprintf(r.stderr, "alias: %s not found\n", name)
					exit.code = 1
					continue
				}
				show(name, als)
				continue
			}

			// TODO: parse any CallExpr perhaps, or even any Stmt
			parser := syntax.NewParser()
			var words []*syntax.Word
			for w, err := range parser.WordsSeq(strings.NewReader(src)) {
				if err != nil {
					r.errf("alias: could not parse %q: %v\n", src, err)
					continue argsLoop
				}
				words = append(words, w)
			}

			r.unshareAlias()
			if r.alias == nil {
				r.alias = make(map[string]alias)
			}
			r.alias[name] = alias{
				args:  words,
				blank: strings.TrimRight(src, " \t") != src,
				unit:  r.aliasExec,
			}
		}
	case "unalias":
		r.unshareAlias()
		// dash parses options left to right and stops at the first operand
		// or --: -a clears every alias and ends the builtin (so -az clears
		// but -za is an illegal option), an unknown letter is an error
		// with status 2, and each name after that is removed, a missing
		// one reported with status 1.
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-a":
				r.alias = nil
				return exit
			default:
				r.errf("unalias: Illegal option %s\n", flag)
				exit.code = 2
				return exit
			}
		}
		for _, name := range fp.args() {
			if _, ok := r.alias[name]; ok {
				delete(r.alias, name)
			} else {
				// dash prints this one without its "$0: LINE: " prefix.
				fmt.Fprintf(r.stderr, "unalias: %s not found\n", name)
				exit.code = 1
			}
		}

	case "trap":
		fp := flagParser{remaining: args}
		callback := "-"
		for fp.more() {
			// dash knows no options here: -l and -p are illegal too.
			r.errf("trap: Illegal option %s\n", fp.flag())
			exit.code = 2
			return exit
		}
		args := fp.args()
		switch len(args) {
		case 0:
			// Print non-default signals, in signal order; like sh, an
			// ignored signal (an empty callback) is listed too, as ''.
			if r.callbackExit != "" || r.exitIgnored {
				r.outf("trap -- %s EXIT\n", trapQuote(r.callbackExit))
			}
			if r.callbackErr != "" || r.errIgnored {
				r.outf("trap -- %s ERR\n", trapQuote(r.callbackErr))
			}
			// Listed in number order, named as kill -l names them, so the
			// real-time signals read RTMIN+n and an unnamed one as its number.
			for n := range rtMax + 1 {
				cb, ok := r.sigTrap[uint8(n)]
				if ok {
					r.outf("trap -- %s %s\n", trapQuote(cb), signalName(n))
				}
			}
		case 1:
			// assume it's a signal, the default will be restored
		default:
			callback = args[0]
			args = args[1:]
		}
		// ERR and EXIT have no default callback, so an empty callback and
		// - both restore the default; like sh, an ignored one (trap '')
		// stays listed as ''.
		ignored := callback == ""
		if callback == "-" {
			callback, ignored = "", false
		}
		for _, arg := range args {
			switch arg {
			case "ERR":
				r.callbackErr, r.errIgnored = callback, ignored
			case "EXIT", "0":
				// 0 is the null signal, which sh reads as EXIT here.
				r.callbackExit, r.exitIgnored = callback, ignored
			default:
				sig, ok := parseSignal(arg)
				if !ok {
					// dash names no shell or line here, fails the
					// builtin with status 1 without ending the script,
					// and keeps the traps set before the bad one.
					fmt.Fprintf(r.stderr, "trap: %s: bad trap\n", arg)
					exit.code = 1
					return exit
				}
				// The process signal handler reads the traps beside
				// the shell's own work, under shellSignal.mu: it
				// mirrors sigTrap so it can tell a trapped signal
				// from one which ends the command running.
				r.shellSignal.mu.Lock()
				if r.sigTrap == nil {
					r.sigTrap = make(map[uint8]string)
				}
				if ignored {
					r.sigTrap[sig] = ""
				} else if callback == "" {
					delete(r.sigTrap, sig)
				} else {
					r.sigTrap[sig] = callback
				}
				r.shellSignal.traps = maps.Clone(r.sigTrap)
				r.shellSignal.mu.Unlock()
				if sig == 17 {
					r.markChldSeen()
				}
			}
		}

	case "readarray", "mapfile":
		dropDelim := false
		delim := "\n"
		fp := flagParser{remaining: args}
		for fp.more() {
			switch flag := fp.flag(); flag {
			case "-t":
				// Remove the delim from each line read
				dropDelim = true
			case "-d":
				value, ok := fp.optValue()
				if !ok {
					return failf(2, "%s: -d: option requires an argument\n", name)
				}
				delim = value
				if delim == "" {
					// Bash sets the delim to an ASCII NUL if provided with an empty
					// string.
					delim = "\x00"
				}
			default:
				return failf(2, "%s: invalid option %q\n", name, flag)
			}
		}

		args := fp.args()
		var arrayName string
		switch len(args) {
		case 0:
			arrayName = "MAPFILE"
		case 1:
			if !syntax.ValidName(args[0]) {
				exit.code = r.invalidIdent(name, args[0])
				return exit
			}
			arrayName = args[0]
		default:
			return failf(2, "%s: Only one array name may be specified, %v\n", name, args)
		}

		vr := expand.Variable{Set: true, Kind: expand.Indexed}
		scanner := bufio.NewScanner(r.stdin)
		scanner.Split(mapfileSplit(delim[0], dropDelim))
		size := 0
		for scanner.Scan() {
			if size += len(scanner.Bytes()); size > internal.MaxExpandSize {
				return fatal(errReadTooLarge)
			} else if len(vr.List) > internal.MaxExpandFields {
				break // [Runner.setVarIn] fails
			}
			vr.List = append(vr.List, scanner.Text())
		}
		if err := scanner.Err(); err != nil {
			return failf(2, "%s: unable to read, %v\n", name, err)
		}
		arrayName, _ = r.resolveName(arrayName)
		checkVar(r.setVar(arrayName, vr))

	default:
		return failf(2, "%s: unsupported builtin\n", name)
	}
	// A failed write is the builtin's error, unless it already failed
	// another way (dash keeps a bad format's status 2). A closed
	// descriptor's "Bad file descriptor" is the redirection's, reported
	// before the builtin runs, so it is not reported here.
	if r.outErr != nil && exit.code == 0 {
		r.errf("%s: I/O error\n", name)
		exit.code = 1
	}
	return exit
}

// ulimitResource is one resource letter ulimit knows, with its dash -a name
// and the unit its value is shown in (1 for a count, 512 for 512-byte
// blocks, 1024 for kbytes).
type ulimitResource struct {
	letter byte
	name   string
	scale  uint64
}

// ulimitResources is dash's set and order: what -a prints and what letters
// are accepted. -r is the realtime priority, which shares the process
// priority limit.
var ulimitResources = []ulimitResource{
	{'t', "time(seconds)", 1},
	{'f', "file(blocks)", 512},
	{'d', "data(kbytes)", 1024},
	{'s', "stack(kbytes)", 1024},
	{'c', "coredump(blocks)", 512},
	{'m', "memory(kbytes)", 1024},
	{'l', "locked memory(kbytes)", 1024},
	{'p', "process", 1},
	{'n', "nofiles", 1},
	{'v', "vmemory(kbytes)", 1024},
	{'x', "locks", 1},
	{'r', "rtprio", 1},
}

// ulimitBuiltin implements ulimit as dash does: -a lists every limit, -H
// and -S choose the hard or soft limit to show or set (both when setting),
// and -f picks the file size. With several resource letters the last one
// wins, and at most one operand may follow the options. Values are shown in
// each resource's unit, "unlimited" for an infinite one; a number too large
// for the limit wraps like dash's unchecked strtoull rather than failing.
func (r *Runner) ulimitBuiltin(args []string) exitStatus {
	all, hard, soft := false, false, false
	letter := byte('f')
	fp := flagParser{remaining: args}
	for fp.more() {
		for _, flag := range []byte(fp.flag()[1:]) {
			switch flag {
			case 'a':
				all = true
			case 'H':
				hard = true
			case 'S':
				soft = true
			default:
				i := slices.IndexFunc(ulimitResources, func(u ulimitResource) bool {
					return u.letter == flag
				})
				if i < 0 {
					r.errf("ulimit: Illegal option -%c\n", flag)
					return exitStatus{code: 2}
				}
				letter = flag
			}
		}
	}
	rest := fp.args()
	if len(rest) > 1 || (all && len(rest) == 1) {
		r.errf("ulimit: too many arguments\n")
		return exitStatus{code: 2}
	}
	if all {
		for _, u := range ulimitResources {
			lim, ok := resourceLimits[u.letter]
			if !ok {
				continue
			}
			rl, err := getResourceLimit(lim.resource)
			if err != nil {
				continue
			}
			r.out(fmt.Sprintf("%-20s %s\n", u.name, ulimitValue(rl.cur, u.scale)))
		}
		return exitStatus{}
	}
	u := ulimitResources[slices.IndexFunc(ulimitResources, func(u ulimitResource) bool {
		return u.letter == letter
	})]
	lim, ok := resourceLimits[u.letter]
	if !ok {
		r.errf("ulimit: Illegal option -%c\n", u.letter)
		return exitStatus{code: 2}
	}
	resource := lim.resource
	rl, err := getResourceLimit(resource)
	if err != nil {
		r.errf("ulimit: %v\n", err)
		return exitStatus{code: 1}
	}
	if len(rest) == 0 {
		value := rl.cur
		if hard && !soft {
			value = rl.max
		}
		r.out(ulimitValue(value, u.scale) + "\n")
		return exitStatus{}
	}
	var value uint64
	if rest[0] != "unlimited" {
		n, ok := ulimitNumber(rest[0])
		if !ok {
			r.errf("ulimit: bad number\n")
			return exitStatus{code: 2}
		}
		value = n * u.scale
	} else {
		value = ^uint64(0)
	}
	if !hard || soft {
		rl.cur = value
	}
	if hard || !soft {
		rl.max = value
	}
	if err := setResourceLimit(resource, rl); err != nil {
		r.errf("ulimit: error setting limit (%v)\n", err)
		return exitStatus{code: 2}
	}
	return exitStatus{}
}

// ulimitNumber parses s as dash's unchecked strtoull does: a run of decimal
// digits (at least one, no sign) whose value wraps modulo 2^64 instead of
// overflowing to an error. ok is false for anything else, which dash reports
// as a "bad number".
func ulimitNumber(s string) (n uint64, ok bool) {
	if s == "" {
		return 0, false
	}
	for i := range s {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + uint64(c-'0')
	}
	return n, true
}

// ulimitValue renders a limit in scale's unit, "unlimited" when infinite.
func ulimitValue(v, scale uint64) string {
	if v == ^uint64(0) {
		return "unlimited"
	}
	return strconv.FormatUint(v/scale, 10)
}

// mapfileSplit returns a suitable Split function for a [bufio.Scanner];
// the code is mostly stolen from [bufio.ScanLines].
func mapfileSplit(delim byte, dropDelim bool) bufio.SplitFunc {
	return func(data []byte, atEOF bool) (advance int, token []byte, err error) {
		if atEOF && len(data) == 0 {
			return 0, nil, nil
		}
		if i := bytes.IndexByte(data, delim); i >= 0 {
			// We have a full newline-terminated line.
			if dropDelim {
				return i + 1, data[0:i], nil
			} else {
				return i + 1, data[0 : i+1], nil
			}
		}
		// If we're at EOF, we have a final, non-terminated line. Return it.
		if atEOF {
			return len(data), data, nil
		}
		// Request more data.
		return 0, nil, nil
	}
}

// printDirs prints the directory stack like `dirs`, top first.
func (r *Runner) printDirs() {
	for i, dir := range slices.Backward(r.dirStack) {
		r.out(dir)
		if i > 0 {
			r.out(" ")
		}
	}
	r.out("\n")
}

func (r *Runner) printOptLine(name string, enabled, supported bool) {
	state := optStatusText(enabled)
	if supported {
		r.outf("%s\t%s\n", name, state)
		return
	}
	r.outf("%s\t%s\t(%q not supported)\n", name, state, optStatusText(!enabled))
}

// printOptsDash lists the shell options the way dash's bare `set -o` does:
// the "Current option settings" header, then NAME padded to 16 columns and
// on|off, in dash's own order.
func (r *Runner) printOptsDash() {
	r.out("Current option settings\n")
	for _, name := range dashOptOrder {
		r.outf("%-16s%s\n", name, optStatusText(*r.posixOptByName(name)))
	}
}

// errReadTooLarge is like the size limit of an expansion,
// for builtins which read input into variables.
var errReadTooLarge = internal.Fatalf("input would exceed %d bytes", internal.MaxExpandSize)

// readLine reads from stdin until delim, or EOF if delim is -1,
// or until nchars characters if nchars is not negative.
// Unless raw, it drops line continuations and keeps other escapes.
func (r *Runner) readLine(ctx context.Context, raw bool, delim, nchars int) ([]byte, error) {
	if r.stdin == nil {
		return nil, errors.New("interp: can't read, there's no stdin")
	}
	if nchars == 0 {
		return nil, nil
	}

	var line []byte
	esc := false
	charStart := 0 // where the character being read starts in line

	stopc := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		r.stdin.SetReadDeadline(time.Now())
		close(stopc)
	})
	defer func() {
		if !stop() {
			// The AfterFunc was started.
			// Wait for it to complete, and reset the file's deadline.
			<-stopc
			r.stdin.SetReadDeadline(time.Time{})
		}
	}()
	for {
		// Read one byte at a time, so that we don't consume
		// any input past what we return.
		var buf [1]byte
		n, err := r.stdin.Read(buf[:])
		if n > 0 {
			b := buf[0]
			switch {
			case !raw && b == '\\' && !esc:
				line = append(line, b)
				charStart = len(line)
				esc = true
			case !raw && b == '\n' && esc:
				// line continuation; drop the trailing backslash
				line = line[:len(line)-1]
				charStart = len(line)
				esc = false
			case !esc && int(b) == delim:
				return line, nil
			default:
				line = append(line, b)
				esc = false
				// Count characters rather than bytes, like Bash in a UTF-8 locale.
				if utf8.FullRune(line[charStart:]) {
					charStart = len(line)
					if nchars--; nchars == 0 {
						return line, nil
					}
				}
			}
			if len(line) > internal.MaxExpandSize {
				return nil, errReadTooLarge
			}
		}
		if err != nil {
			return line, err
		}
	}
}

func (r *Runner) changeDir(ctx context.Context, cmd, path string) uint8 {
	return r.changeDirTo(ctx, cmd, path, false)
}

// changeDirTo changes to path, resolving symlinks first when physical is
// set (cd -P). A plain failure is dash's "can't cd to PATH", status 2. A
// handler's own reason (an offline member, an unknown machine) is printed
// instead, as a redirect prints it: "cd: beta is offline" reads as the
// machine, not as a missing directory.
func (r *Runner) changeDirTo(ctx context.Context, cmd, path string, physical bool) uint8 {
	apath, err := r.checkDir(ctx, path)
	if err != nil {
		if errors.Is(err, errCheckDir) {
			r.errf("%s: can't cd to %s\n", cmd, path)
		} else {
			// The reason is the handler's own text, not sh's: sh never says
			// "is offline" or names a machine, and the line prefix
			// ("bssh: 1: ") would read as part of it, so it stands alone.
			fmt.Fprintf(r.stderr, "%s: %v\n", cmd, err)
		}
		return 2
	}
	if physical {
		if resolved, err := filepath.EvalSymlinks(apath); err == nil {
			apath = resolved
		}
	}
	// Like dash, a read-only PWD or OLDPWD fails the cd with status 2 but
	// does not end it: the directory still changes.
	for _, name := range [...]string{"PWD", "OLDPWD"} {
		if _, vr := r.resolveName(name); vr.ReadOnly {
			r.errf("%s: %s: %v\n", cmd, name, errReadOnly)
			r.Dir = apath
			r.dirStack[len(r.dirStack)-1] = apath
			return 2
		}
	}
	r.setDir(apath)
	return 0
}

// errCheckDir marks checkDir's own failure, which is dash's "can't cd":
// the path named, not Go's syscall.
var errCheckDir = errors.New("checkDir")

// PathReasonError is an error from a path handler written for the person
// (an offline member, an unknown machine), not an OS syscall: cd prints its
// text as it is, where an OS error is dash's "can't cd to PATH".
type PathReasonError interface {
	error
	// PathReason returns the reason to print, marking the error as the
	// handler's own rather than an OS one.
	PathReason() error
}

// cdReason is the reason to print for a failed stat or access under cd, or
// nil when dash's "can't cd to PATH" is right. dash words every failed
// chdir itself ("not a directory" is never shown), so only a handler's own
// message is printed: an offline member or an unknown machine, and a lazy
// mount's error, which is not an OS one either.
func (r *Runner) cdReason(err error) error {
	// A handler may hand its reason wrapped in a PathError or bare (an
	// offline member's stat comes bare): both are the handler's own text,
	// so look for it in the whole error, and print it as it is.
	var reason PathReasonError
	if errors.As(err, &reason) {
		return reason.PathReason()
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return nil
	}
	if errors.Is(err, errCheckDir) {
		return nil
	}
	return err
}

// checkDir resolves path to an absolute directory which can be changed to.
// A handler's own error is returned as it came (a PathError for an offline
// member or an unknown machine, or that reason unwrapped, or a lazy mount's);
// a plain OS failure is dash's "can't cd to PATH" with a specific reason.
func (r *Runner) checkDir(ctx context.Context, path string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("%w: empty directory path", errCheckDir)
	}
	apath := r.absPath(path)
	info, err := r.stat(ctx, apath)
	if err != nil {
		if reason := r.cdReason(err); reason != nil {
			return "", reason
		}
		return "", fmt.Errorf("%w: no such file or directory: %q", errCheckDir, path)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%w: no such file or directory: %q", errCheckDir, path)
	}
	if err := r.access(ctx, apath, AccessExec); err != nil {
		if reason := r.cdReason(err); reason != nil {
			return "", reason
		}
		return "", fmt.Errorf("%w: permission denied: %q", errCheckDir, path)
	}
	return apath, nil
}

// cdpathSearch looks a relative name up in CDPATH, as dash does: the search
// applies unless the operand starts with "/", is ".", or starts with "./".
// Each entry is tried in order (an empty entry is the current directory) and
// the first directory hit wins, even over the current directory. dash echoes
// the hit to stdout unless the entry is empty.
func (r *Runner) cdpathSearch(ctx context.Context, path string) (string, bool) {
	if path != "" && (path[0] == '/' || path == "." || strings.HasPrefix(path, "./")) {
		return "", false
	}
	for _, entry := range strings.Split(r.envGet("CDPATH"), ":") {
		full := absPath(r.Dir, entry+"/"+path)
		if entry == "" {
			full = path
			if full == "" {
				full = r.Dir
			}
		}
		if info, err := r.stat(ctx, full); err != nil || !info.IsDir() {
			continue
		}
		if entry != "" {
			r.outf("%s\n", full)
		}
		return full, true
	}
	return "", false
}
func (r *Runner) setDir(path string) {
	r.Dir = path
	r.dirStack[len(r.dirStack)-1] = path // the top is the current directory
	r.setVarString("OLDPWD", r.envGet("PWD"))
	r.setVarString("PWD", path)
}

func absPath(dir, path string) string {
	if path == "" {
		return ""
	}
	ps := internal.PathsFor(dir)
	if !ps.IsAbs(path) {
		path = ps.Join(dir, path)
	}
	// Note that [filepath.Join] cleans its result, but an already absolute
	// path needs cleaning too, such as turning "/a/../b" into "/b".
	return ps.Clean(path)
}

func (r *Runner) absPath(path string) string {
	return absPath(r.Dir, path)
}

// flagParser is used to parse builtin flags.
//
// It's similar to the getopts implementation, but with some key differences.
// First, the API is designed for Go loops, making it easier to use directly.
// Second, it doesn't require the awkward ":ab" syntax that getopts uses.
// Third, it supports "+a" flags as well as "-a" when plus is set, which only
// set and declare need; every other bash builtin takes "+a" as an operand.
type flagParser struct {
	current   string
	remaining []string
	plus      bool
}

func (p *flagParser) more() bool {
	if p.current != "" {
		// We're still parsing part of "-ab".
		return true
	}
	if len(p.remaining) == 0 {
		// Nothing left.
		p.remaining = nil
		return false
	}
	arg := p.remaining[0]
	if arg == "--" {
		// We explicitly stop parsing flags.
		p.remaining = p.remaining[1:]
		return false
	}
	if len(arg) < 2 || (arg[0] != '-' && (arg[0] != '+' || !p.plus)) {
		// The next argument is not a flag.
		// Like in Bash, this includes a lone dash or plus.
		return false
	}
	// More flags to come.
	return true
}

func (p *flagParser) flag() string {
	arg := p.current
	if arg == "" {
		arg = p.remaining[0]
		p.remaining = p.remaining[1:]
	} else {
		p.current = ""
	}
	if len(arg) > 2 {
		// We have "-ab", so return "-a" and keep "-b".
		p.current = arg[:1] + arg[2:]
		arg = arg[:2]
	}
	return arg
}

func (p *flagParser) value() string {
	if len(p.remaining) == 0 {
		return ""
	}
	arg := p.remaining[0]
	p.remaining = p.remaining[1:]
	return arg
}

// optValue returns the argument to the last flag, attached or not.
func (p *flagParser) optValue() (string, bool) {
	if p.current != "" {
		value := p.current[1:]
		p.current = ""
		return value, true
	}
	if len(p.remaining) == 0 {
		return "", false
	}
	return p.value(), true
}

func (p *flagParser) args() []string { return p.remaining }

// getopts is dash's option scan state: shellparam.optind and optoff. OPTIND
// mirrors optind after each call, and writing OPTIND resets both.
type getopts struct {
	optind int // 1-based index of the next word to read
	optoff int // byte offset in that word, -1 at a word boundary
}

// Why a scan did not produce a usable option.
const (
	getoptsOK = iota
	getoptsIllegal
	getoptsMissing
)

// next scans one option like dash's getopts in options.c: it reads the word
// at optind, continuing inside it at optoff, and leaves optind/optoff on the
// next option. opt is the option letter, '?' when done or illegal, or ':'
// for a missing argument when optstr starts with ':'. setArg says whether
// OPTARG was set, to arg.
func (g *getopts) next(optstr string, words []string) (opt byte, arg string, setArg bool, reason int, done bool) {
	opt = '?'
	ind, off := g.optind, g.optoff
	if ind < 1 {
		// The zero value is before the first word: start there, like
		// dash's OPTIND=1 with no in-word offset.
		ind, off = 1, -1
	}
	g.optind = -1
	next := ind - 1 // 0-based index of the next word
	wordIdx, pos := -1, 0
	if ind > 1 && off >= 0 && next-1 >= 0 && next-1 < len(words) && off < len(words[next-1]) {
		wordIdx, pos = next-1, off
	}
	if wordIdx < 0 {
		// The current word is done; advance to the next one.
		if next >= len(words) {
			g.optind = next + 1
			return opt, "", false, getoptsOK, true
		}
		w := words[next]
		if len(w) < 2 || w[0] != '-' {
			g.optind = next + 1
			return opt, "", false, getoptsOK, true
		}
		next++
		wordIdx, pos = next-1, 1
		if w[1] == '-' && len(w) == 2 {
			// `--` ends the options; OPTIND points past it.
			g.optind = next + 1
			return opt, "", false, getoptsOK, true
		}
	}
	w := words[wordIdx]
	c := w[pos]
	pos++

	// Find c in optstr, skipping the ':' which follows an option letter.
	q := 0
	for q < len(optstr) && optstr[q] != c {
		q++
		if q < len(optstr) && optstr[q] == ':' {
			q++
		}
	}
	if q >= len(optstr) {
		// An unknown option. With a leading ':' in optstr, OPTARG gets the
		// letter; otherwise the caller prints `Illegal option -x`.
		arg = string(c)
		if strings.HasPrefix(optstr, ":") {
			setArg = true
		}
		g.optoff = pos
		g.optind = next + 1
		return opt, arg, setArg, getoptsIllegal, false
	}
	q++
	if q < len(optstr) && optstr[q] == ':' {
		// The option takes an argument: the rest of the word, or the next.
		switch {
		case pos < len(w):
			arg, setArg = w[pos:], true
			pos = len(w)
		case next < len(words):
			arg, setArg = words[next], true
			next++
			pos = -1
		default:
			arg = string(c)
			if strings.HasPrefix(optstr, ":") {
				setArg = true
				opt = ':'
			}
			g.optoff = -1
			g.optind = next + 1
			return opt, arg, setArg, getoptsMissing, false
		}
	} else {
		arg, setArg = "", true
	}
	g.optoff = pos
	g.optind = next + 1
	return c, arg, setArg, getoptsOK, false
}

// optStatusText returns a shell option's status text display
func optStatusText(status bool) string {
	if status {
		return "on"
	}
	return "off"
}

// umaskClause matches one symbolic mode clause, like `u=rwx` or `g+w`.
var umaskClause = regexp.MustCompile(`^([ugoa]*)([-+=])([rwx]*)$`)

// parseUmask parses a umask operand, either octal or symbolic like
// `u=rwx,g+w,o-rx`, as dash does: an octal one is any number of octal
// digits (07777 is 0777, as the mask only has nine bits), and a symbolic
// one modifies the permissions the current mask leaves on, an omitted who
// meaning `a`. Unlike bash, a clause may not chain operators, as in
// `u+r-w`. An error is dash's own wording: "Illegal number: N" for an
// operand of digits that is not octal, "Illegal mode: M" for anything else
// it cannot read as a symbolic mode.
func parseUmask(cur os.FileMode, s string) (os.FileMode, error) {
	if n, err := strconv.ParseUint(s, 8, 32); err == nil {
		return os.FileMode(n) & 0o777, nil
	} else if s != "" && s[0] >= '0' && s[0] <= '9' {
		return 0, fmt.Errorf("Illegal number: %s", s)
	}
	bits := ^cur & 0o777
	for clause := range strings.SplitSeq(s, ",") {
		m := umaskClause.FindStringSubmatch(clause)
		if m == nil {
			return 0, fmt.Errorf("Illegal mode: %s", s)
		}
		who := modeBits(cmp.Or(m[1], "a"), "ugoa", 0o700, 0o070, 0o007, 0o777)
		perm := modeBits(m[3], "rwx", 0o444, 0o222, 0o111)
		switch m[2] {
		case "+":
			bits |= perm & who
		case "-":
			bits &^= perm & who
		case "=":
			bits = bits&^who | perm&who
		}
	}
	return ^bits & 0o777, nil
}

// modeBits ors the bits for each byte of s by its index in letters.
func modeBits(s, letters string, bits ...os.FileMode) (got os.FileMode) {
	for i := range len(s) {
		got |= bits[strings.IndexByte(letters, s[i])]
	}
	return got
}

var permNames = [8]string{"", "x", "w", "wx", "r", "rx", "rw", "rwx"}

// umaskString renders a mask as `umask -S` does: the permissions it leaves
// on, not the ones it masks off.
func umaskString(mask os.FileMode) string {
	p := ^mask & 0o777
	return fmt.Sprintf("u=%s,g=%s,o=%s", permNames[p>>6&7], permNames[p>>3&7], permNames[p&7])
}

// runEnable implements the enable builtin. Disabling a builtin makes the shell
// fall through to the exec handler for that name, like in bash.
func (r *Runner) runEnable(args []string) exitStatus {
	var disable, printAll, specialOnly bool
	rest := args
	for len(rest) > 0 && strings.HasPrefix(rest[0], "-") && len(rest[0]) > 1 {
		flag := rest[0]
		if flag == "--" {
			rest = rest[1:]
			break
		}
		for _, c := range flag[1:] {
			switch c {
			case 'n':
				disable = true
			case 'a':
				printAll = true
			case 'p':
				// Only picks the output format, which is the only one we have.
			case 's':
				specialOnly = true
			case 'd', 'f':
				r.errf("enable: loadable builtins are not supported\n")
				return exitStatus{code: 2}
			default:
				r.errf("enable: -%c: invalid option\n", c)
				r.errf("enable: usage: %s\n", helpTable["enable"].synopsis)
				return exitStatus{code: 2}
			}
		}
		rest = rest[1:]
	}

	if len(rest) == 0 {
		names := posixSpecialBuiltins
		if !specialOnly {
			names = slices.Sorted(maps.Keys(helpTable))
		}
		for _, name := range names {
			if !bashBuiltin(name) {
				continue // such as a keyword with its own help entry
			}
			off := r.disabledBuiltins[name]
			// Like bash, -a lists all builtins, -n the disabled ones,
			// and otherwise only the enabled ones are listed.
			if !printAll && off != disable {
				continue
			}
			if off {
				r.outf("enable -n %s\n", name)
			} else {
				r.outf("enable %s\n", name)
			}
		}
		return exitStatus{}
	}

	exit := exitStatus{}
	for _, name := range rest {
		if !bashBuiltin(name) {
			r.errf("enable: %s: not a shell builtin\n", name)
			exit.code = 1
			continue
		}
		if !disable {
			delete(r.disabledBuiltins, name)
			continue
		}
		if slices.Contains(declBuiltins, name) {
			r.errf("enable: %s: disabling this builtin is not supported\n", name)
			exit.code = 1
			continue
		}
		if r.disabledBuiltins == nil {
			r.disabledBuiltins = make(map[string]bool)
		}
		r.disabledBuiltins[name] = true
	}
	return exit
}

// monitorArg takes `-m`/`+m` (and the same inside a flag group) and
// `-o monitor`/`+o monitor` out of set's arguments: dash's job control needs
// a terminal, and what it does is [Runner.SetMonitor]'s, not an option bit.
// It returns the arguments without them, whether one was given, and whether
// a lone `-` was among them: dash lists nothing for `set -`, even though
// POSIX says a lone dash turns off -x and -v.
func monitorArg(args []string) (rest []string, enable, found, loneDash bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-" {
			loneDash = true
		}
		if len(arg) < 2 || (arg[0] != '-' && arg[0] != '+') {
			rest = append(rest, args[i:]...)
			return rest, enable, found, loneDash
		}
		if arg == "-o" || arg == "+o" {
			if i+1 < len(args) && args[i+1] == "monitor" {
				enable, found = arg == "-o", true
				i++
				continue
			}
		}
		if strings.HasPrefix(arg, "-m") || strings.HasPrefix(arg, "+m") ||
			(len(arg) > 2 && (arg[0] == '-' || arg[0] == '+') && strings.ContainsRune(arg[1:], 'm')) {
			enable, found = arg[0] == '-', true
			arg = strings.Replace(arg, "m", "", 1)
			if len(arg) > 1 {
				rest = append(rest, arg)
			}
			continue
		}
		rest = append(rest, arg)
	}
	return rest, enable, found, loneDash
}
