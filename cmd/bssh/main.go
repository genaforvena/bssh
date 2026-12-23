// Command bssh is SSH to a network rather than a machine. See docs/design.md.
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/genaforvena/bssh/internal/join"
	"github.com/genaforvena/bssh/internal/netfile"
	"github.com/genaforvena/bssh/internal/session"
	"github.com/genaforvena/bssh/internal/usage"
)

const usageText = `usage:
  bssh NETWORK                         open a shell on the network
  bssh NETWORK COMMAND [ARG...]        run one command line on the network, as ssh does
  bssh NETWORK SCRIPT [ARG...]         run the shell program SCRIPT on the network
  bssh join NETWORK [--sudo]            set every machine of NETWORK up (needs admin rights once per machine)
  bssh networks                        list the networks in the config directory
  bssh new NAME                        create an empty network NAME
  bssh add NAME MEMBER DESTINATION  add a machine to network NAME (DESTINATION is user@host, host,
                                    local, host light, or adb:SERIAL)
  bssh remove NAME MEMBER              take a machine out of network NAME
  bssh show [NETWORK]                  show a network's file, machines and lookup order
  bssh usage [--since 24h] [--last N] [--only WHO]  summarise the usage log: runs, failures, errors, slowest, who
                                    --last N lists just the N most recent runs (--summary adds the totals)
                                    --only WHO keeps one caller: terminal, service or program
  bssh --version                       print the version of the running bssh

A NETWORK is a name like home (looked up in the config directory) or a path to a network file.
The config directory is $BSSH_CONFIG_DIR, else bssh under the user config directory.
`

// usageFlagsText is `bssh usage --help`: the flags in bssh's own one-line
// style, not the flag package's dump. usageText names the same four.
const usageFlagsText = `bssh usage [--since DURATION] [--last COUNT] [--only WHO] [--summary]
  --since DURATION  only runs started within this duration, e.g. 24h
  --last COUNT      list just the COUNT most recent runs with their exit codes (0: the last few);
                    --summary adds the totals, days, errors, slowest and who lines
  --summary         the whole summary, even with --last
  --only WHO        keep only runs by this caller: terminal, service or program
`

// commands are bssh's own command words, for a hint when a person typed one
// wrong: `bssh shwo home` is a mistyped `show`, not a machine named shwo
// (#1139). dispatch's switch is the list that runs them; this is what to
// suggest from.
var commands = []string{"add", "help", "join", "networks", "new", "remove", "show", "usage", "version"}

// run is one bssh run as the usage log records it: the command words, the
// network when one was named, the members it touched, and what bssh printed
// to stderr (for the first error line).
type run struct {
	start   time.Time
	cmd     []string
	net     string
	members []string
	errOut  bytes.Buffer
}

// buildVersion is the commit the installed binary was built from, set by
// tools/install.sh with -ldflags "-X main.buildVersion=<sha>". A plain go
// build leaves it empty.
var buildVersion string

// version is what `bssh --version` prints: the commit the installed binary was
// built from when tools/install.sh set it, else the module version Go stamps
// into the binary (v0.0.0-<date>-<sha> from a checkout, "(devel)" from a plain
// go build), so a person can tell which build is running.
func version() string {
	if buildVersion != "" {
		return "bssh " + buildVersion
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "bssh (unknown version)"
	}
	return "bssh " + info.Main.Version
}

func main() {
	os.Exit(runMain(os.Args[1:]))
}

// run is one bssh run: it runs what was asked and returns the exit status,
// recording the run first.
func runMain(args []string) int {
	r := &run{start: time.Now(), cmd: args}
	// A terminating signal still leaves the run's line (design.md, "Usage
	// log"): it cancels the run instead of killing bssh at once, then bssh
	// records and exits with the signal's status, as a shell reports it
	// (128+n). SIGINT belongs to the command running (see session.Run),
	// so it keeps its default end here.
	//
	// A session run (bssh NAME ...) is the exception: there bssh is a shell,
	// and the signal is the shell's own, so the session registers it and the
	// shell's trap or default end decides (see session.Run). Only the other
	// commands cancel here.
	end := make(chan os.Signal, 1)
	var got atomic.Int32
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if !sessionRun(r.cmd) {
		signal.Notify(end, terminating...)
		defer signal.Stop(end)
		go func() {
			s, ok := <-end
			if !ok {
				return
			}
			got.Store(int32(s.(syscall.Signal))) //nolint:gosec // a signal number is 1..64
			stop()
		}()
	}
	err := r.do(ctx)
	code := 0
	var status session.ExitStatus
	switch {
	case err == nil:
	case errors.As(err, &status):
		code = status.ExitCode()
	default:
		fmt.Fprintln(r.stderr(), "bssh:", err)
		code = 1
	}
	if sig := syscall.Signal(got.Load()); sig != 0 {
		code = 128 + int(sig)
	}
	r.record(code)
	return code
}

// sessionRun reports whether the command line opens a session, the shell on a
// network (`bssh NAME ...`), by what dispatch does with it: every word that is
// not one of its own commands names a network, as ssh's host does.
func sessionRun(cmd []string) bool {
	if len(cmd) == 0 {
		return false
	}
	switch cmd[0] {
	case "-v", "--version", "version", "join", "networks", "new", "add", "remove", "show",
		"usage", "-h", "--help", "help", session.HolderCommand:
		return false
	case "--":
		// `bssh -- NAME ...` is `bssh NAME ...`, as ssh's `--` is: the owner
		// typed it, and without this the "--" was taken for a network.
		return len(cmd) > 1
	}
	return true
}

// terminating are the signals that end a run from outside: a service stop, a
// hangup or a quit must still record the run. SIGKILL cannot be caught.
var terminating = []os.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT}

// do runs what was asked and returns its error.
func (r *run) do(ctx context.Context) error {
	// Drop one leading "--", as ssh and runSession do: `bssh -- home ...` is
	// `bssh home ...`, not a network named "--".
	if cmd := r.cmd; len(cmd) > 0 && cmd[0] == "--" {
		r.cmd = cmd[1:]
	}
	if len(r.cmd) == 0 {
		return runOverview()
	}
	return dispatch(ctx, r, r.cmd[0], r.cmd[1:])
}

// record appends this run to the usage log. It never changes the run's
// output or status: the log's own errors are dropped.
func (r *run) record(code int) {
	dir, err := usage.Dir()
	if err != nil {
		return
	}
	usage.Record(dir, usage.Entry{
		When:    r.start,
		Who:     usage.Who(isTTY(os.Stdin), isTTY(os.Stdout), os.Getenv("INVOCATION_ID")),
		Net:     r.net,
		Cmd:     usage.Cut(r.cmd),
		RC:      code,
		Elapsed: time.Since(r.start),
		Err:     usage.FirstError(r.errOut.String()),
		Members: r.members,
	})
}

// isTTY reports whether f is a terminal.
func isTTY(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// stderr is os.Stderr, also kept for the log's first error line.
func (r *run) stderr() io.Writer { return io.MultiWriter(os.Stderr, &r.errOut) }

// runOverview is what `bssh` alone prints: where networks are kept, which ones
// exist, and what to type next. It is not an error, so it exits 0.
func runOverview() error {
	dir, err := netfile.ConfigDir()
	if err != nil {
		return err
	}
	paths, err := netfile.List(dir)
	if err != nil {
		return err
	}
	fmt.Printf("networks in %s:\n", dir)
	for _, path := range paths {
		fmt.Printf("  %s\n", strings.TrimSuffix(filepath.Base(path), netfile.Ext))
	}
	if len(paths) == 0 {
		fmt.Println("  (none)")
		fmt.Println("create one with bssh new NAME")
	} else {
		fmt.Println("open one with bssh NAME, or set one up with bssh join NAME")
	}
	fmt.Println("bssh help lists every command.")
	return nil
}

// wantsHelp reports whether the words after a command ask for its help:
// --help or -h before any `--` (`bssh show --help`, `bssh add --help`,
// `bssh usage -h`). Every command answers them the same way, before its own
// argument parsing reads them as a network name or arguments (#1182:
// `bssh show --help` said "no network --help", `bssh add --help` "want
// NETWORK MEMBER SSH-DESTINATION, got 1 arguments", and `bssh new --help`
// created a network named --help).
func wantsHelp(args []string) bool {
	for _, a := range args {
		if a == "--" {
			return false
		}
		if a == "-h" || a == "--help" {
			return true
		}
	}
	return false
}

// dispatch runs the subcommand named by the first argument, or opens a
// session on a network when it is a network.
func dispatch(ctx context.Context, r *run, cmd string, args []string) error {
	// --help and -h after a command word are its help, for every command and
	// before any of them reads its arguments: the usage text names the
	// commands and `bssh help` prints it. "usage" keeps its own flag set,
	// which prints its flags, and a session's flags belong to the shell
	// command after the network (`bssh home -h` runs `-h` on home).
	if wantsHelp(args) && cmd != "usage" && !sessionRun([]string{cmd}) {
		fmt.Print(usageText)
		return nil
	}
	switch cmd {
	case "-v", "--version", "version":
		fmt.Println(version())
		return nil
	case "join":
		if err := noJoinFromWake(r, "join", args); err != nil {
			return err
		}
		return runJoin(r, args)
	case "networks":
		return runNetworks()
	case "new":
		if err := noJoinFromWake(r, "new", args); err != nil {
			return err
		}
		return runNew(args)
	case "add":
		if err := noJoinFromWake(r, "add", args); err != nil {
			return err
		}
		return runAdd(args)
	case "remove":
		if err := noJoinFromWake(r, "remove", args); err != nil {
			return err
		}
		return runRemove(args)
	case "show":
		return runShow(r, args)
	case "usage":
		return runUsage(args)
	case "-h", "--help", "help":
		fmt.Print(usageText)
		return nil
	case session.HolderCommand:
		return session.RunHolder(args)
	}
	return runSession(ctx, r, cmd, args)
}

// runNetworks lists the network files of the config directory, one name per line.
func runNetworks() error {
	dir, err := netfile.ConfigDir()
	if err != nil {
		return err
	}
	paths, err := netfile.List(dir)
	if err != nil {
		return err
	}
	for _, path := range paths {
		fmt.Println(strings.TrimSuffix(filepath.Base(path), netfile.Ext))
	}
	if len(paths) == 0 {
		fmt.Fprintf(os.Stderr, "no networks in %s\n", dir)
	}
	return nil
}

// runUsage summarises the usage log: runs per day, failures, the most common
// errors with one example command, the slowest commands and who ran them.
// --since takes a duration (24h, 90m, 168h) and keeps runs started after it;
// --last N adds the N most recent runs with their exit codes (all of them,
// newest first, when N is 0: it is capped at internal/usage's lastShown).
func runUsage(args []string) error {
	args, err := usageArgs(args)
	if err != nil {
		return err
	}
	var since time.Duration
	var last int
	var only string
	var summary bool
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	// The flag package prints its own dump on a bad --since value too, so
	// the dump is held back: every error it can give here is worded below.
	var flagErr bytes.Buffer
	fs.SetOutput(&flagErr)
	fs.DurationVar(&since, "since", 0, "only runs started within this duration, e.g. 24h")
	fs.IntVar(&last, "last", -1, "list just the N most recent runs with their exit codes (0: the last few)")
	fs.StringVar(&only, "only", "", "keep only runs by this caller: terminal, service or program")
	fs.BoolVar(&summary, "summary", false, "the whole summary, even with --last")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			// The flag package's own dump ("Usage of usage:", "-last int")
			// is not bssh's help style, and it is the first thing a person
			// sees for `bssh usage --help` (the owner ran it twice): one
			// line per flag, as usageText has it.
			fmt.Print(usageFlagsText)
			return nil // --help printed the flags; asking for help is not a failure
		}
		if strings.Contains(err.Error(), "flag -since") {
			if v := sinceValue(args); v != "" {
				return fmt.Errorf("usage: --since wants a duration, not %q: bssh usage --since 24h", v)
			}
			return fmt.Errorf("usage: --since wants a duration, e.g. bssh usage --since 24h")
		}
		if bad := unknownUsageFlag(args); bad != "" {
			return fmt.Errorf("usage: no flag %s: bssh usage takes --since DURATION, --last COUNT, --only WHO and --summary (bssh usage --help lists them)", bad)
		}
		_, _ = os.Stderr.Write(flagErr.Bytes())
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("usage takes no arguments, only --since, --last, --only and --summary: bssh usage [--since 24h] [--last N] [--only WHO] [--summary]")
	}
	if only != "" {
		w := usage.Caller(only)
		if w == "" {
			return fmt.Errorf("usage: --only wants terminal, service or program, not %q: bssh usage --only WHO", only)
		}
		only = w
	}
	lastOnly, err := usageLastOnly(fs, last, summary)
	if err != nil {
		return err
	}
	dir, err := usage.Dir()
	if err != nil {
		return err
	}
	entries, _, err := usage.ReadLog(usage.Path(dir))
	if err != nil {
		return err
	}
	var after time.Time
	if since > 0 {
		after = time.Now().Add(-since)
	}
	if last == 0 {
		last = usage.LastShown()
	}
	report := usage.Summarize(entries, after, max(last, 0), only)
	report.LastOnly = lastOnly
	for _, line := range report.Lines() {
		fmt.Println(line)
	}
	return nil
}

// usageLastOnly reports whether --last alone was asked for: the aggregates
// are over the whole span and bury the runs a person just typed (#1368), so
// they are dropped then. --summary asks for them back, and any other flag
// (--since, --only) is a filter worth its totals. A bad count is refused.
func usageLastOnly(fs *flag.FlagSet, last int, summary bool) (bool, error) {
	lastSet, others := false, false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "last" {
			lastSet = true
		} else if f.Name != "summary" {
			others = true
		}
	})
	if lastSet && last < 0 {
		return false, fmt.Errorf("usage: --last wants a count, not %d: bssh usage --last N", last)
	}
	return lastSet && !summary && !others, nil
}

// unknownUsageFlag is the first word of `bssh usage` that looks like a flag
// but is none of its four, for a sentence instead of the flag package's dump
// ("flag provided but not defined: -fail", the owner's `--last 3 --fail`).
// An operand after -- is not a flag, and a word after --last or --since is
// their value, already checked by usageArgs.
func unknownUsageFlag(args []string) string {
	skip := false
	for _, arg := range args {
		if skip {
			skip = false // the value of --last, --since or --only
			continue
		}
		if arg == "--" {
			return ""
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			continue
		}
		name, _, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		switch name {
		case "since", "last", "only":
			skip = !hasValue
		case "summary":
		case "h", "help":
			return ""
		default:
			return arg
		}
	}
	return ""
}

// usageArgs checks the --last, --since and --only words of `bssh usage`
// before the flag package reads them. The flag package would read the word
// after --last as --last's value even when it looks like another flag
// (`--last -x` says "flag provided but not defined: -x", `--last -1` the
// same), and a bare --last says "flag needs an argument". Both are one
// mistake -- --last wants a count -- so it is refused here in one sentence
// (owner report #1081). --since or --only after --last is read as the flag it
// is: `--last --since 24h` means both. One-dash flags are spelled --flag here
// so the flag package stops at the first operand, as it does for
// `--last 5 extra`.
func usageArgs(args []string) ([]string, error) {
	var rest []string
	for i := range args {
		arg := args[i]
		for _, name := range []string{"last", "since", "only"} {
			if arg == "-"+name {
				arg = "--" + name
			} else if v, ok := strings.CutPrefix(arg, "-"+name+"="); ok {
				arg = "--" + name + "=" + v
			}
		}
		switch {
		case arg == "--last":
			next := ""
			if i+1 < len(args) {
				next = args[i+1]
			}
			switch {
			case isFlagWord(next):
				// bare --last, or a second one after a count: the last few
				rest = append(rest, "--last=0")
				continue
			case !isCount(next):
				return nil, fmt.Errorf("usage: --last wants a count, not %q: bssh usage --last N", next)
			}
		case arg == "--since":
			if i+1 == len(args) {
				return nil, fmt.Errorf("usage: --since wants a duration, e.g. bssh usage --since 24h")
			}
			if badSince(args[i+1]) {
				return nil, fmt.Errorf("usage: --since wants a duration, not %q: bssh usage --since 24h", args[i+1])
			}
		case strings.HasPrefix(arg, "--last="):
			if v := arg[len("--last="):]; !isCount(v) {
				return nil, fmt.Errorf("usage: --last wants a count, not %q: bssh usage --last N", v)
			}
		case strings.HasPrefix(arg, "--since="):
			if v := arg[len("--since="):]; v != "" && badSince(v) {
				return nil, fmt.Errorf("usage: --since wants a duration, not %q: bssh usage --since 24h", v)
			}
		}
		rest = append(rest, arg)
	}
	return rest, nil
}

// isFlagWord reports whether a word after --last is the next flag rather
// than its count: nothing left, or a --since, --only or --summary written
// either way.
func isFlagWord(s string) bool {
	return s == "" || strings.HasPrefix(s, "-since") || strings.HasPrefix(s, "--since") ||
		strings.HasPrefix(s, "-only") || strings.HasPrefix(s, "--only") ||
		strings.HasPrefix(s, "-summary") || strings.HasPrefix(s, "--summary")
}

// badSince reports whether a word after --since is a dash word that cannot
// be its value: another flag ("--last", "-x") or a negative span ("-24h"),
// which keeps no run and would summarize nothing without saying why. A
// positive duration is fine even when written with a dash word's shape.
func badSince(s string) bool {
	if !strings.HasPrefix(s, "-") {
		return false
	}
	d, err := time.ParseDuration(s)
	return err != nil || d < 0
}

// isCount reports whether s is a whole number, optionally negative: a
// --last value. The flag package accepts it, so it must not be read as
// another flag when deciding whether --last was left bare.
func isCount(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}

// sinceValue is the value written after --since (or -since), for the error
// that replaces the flag package's dump.
func sinceValue(args []string) string {
	for i, arg := range args {
		if (arg == "--since" || arg == "-since") && i+1 < len(args) {
			return args[i+1]
		}
		if v, ok := strings.CutPrefix(arg, "--since="); ok {
			return v
		}
		if v, ok := strings.CutPrefix(arg, "-since="); ok {
			return v
		}
	}
	return ""
}

// runNew creates an empty network file, refusing to replace an existing one.
// `bssh new alpha beta.example` (the owner's run) wrote name and member
// into `new`, which takes only a name: the extra arguments are named back as
// the likely mistake, as `add`/`remove` do when their two arguments are
// swapped, so the line says what to type instead of only counting words.
func runNew(args []string) error {
	switch len(args) {
	case 1:
	case 2:
		name, member := args[0], args[1]
		return fmt.Errorf("new: want exactly one network name, got 2 arguments (new takes only NAME: did you mean 'bssh new %s' then 'bssh add %s %s SSH-DESTINATION'?)", name, name, member)
	default:
		return fmt.Errorf("new: want exactly one network name, got %d arguments", len(args))
	}
	dir, err := netfile.ConfigDir()
	if err != nil {
		return err
	}
	path, err := netfile.New(dir, args[0])
	if err != nil {
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("new: %s already exists (%s); pick another name, or edit it with bssh add %s MEMBER SSH-DESTINATION / bssh remove %s MEMBER, or delete the file",
				args[0], filepath.Join(dir, args[0]+netfile.Ext), args[0], args[0])
		}
		return fmt.Errorf("new: %w", err)
	}
	fmt.Printf("created %s\n", path)
	return nil
}

// runAdd appends one machine to an existing network.
func runAdd(args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("add: want NETWORK MEMBER SSH-DESTINATION, got %d arguments", len(args))
	}
	dir, err := netfile.ConfigDir()
	if err != nil {
		return err
	}
	path, err := netfile.Find(dir, args[0])
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("add: no network %s%s; %s", args[0], swappedHint(dir, "add", "NAME MEMBER SSH-DESTINATION", args[0], args[1], args[2]), knownNetworks(dir))
		}
		return err
	}
	if err := netfile.Append(path, args[1], args[2]); err != nil {
		return fmt.Errorf("add: %w", err)
	}
	fmt.Printf("%s: added %s\n", filepath.Base(path), args[1])
	return nil
}

// runRemove takes one machine out of an existing network, by name.
func runRemove(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("remove: want NETWORK MEMBER, got %d arguments", len(args))
	}
	dir, err := netfile.ConfigDir()
	if err != nil {
		return err
	}
	path, err := netfile.Find(dir, args[0])
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove: no network %s%s; %s", args[0], swappedHint(dir, "remove", "NAME MEMBER", args[0], args[1]), knownNetworks(dir))
		}
		return err
	}
	if err := netfile.Remove(path, args[1]); err != nil {
		return fmt.Errorf("remove: %w", err)
	}
	fmt.Printf("%s: removed %s\n", filepath.Base(path), args[1])
	return nil
}

// swappedHint names the command a person meant when the network argument is
// no network but the member argument is one: `bssh remove me2 demo` has the
// two the wrong way round, and "no network me2" alone does not show it. It
// names the network's own spelling (demo.net -> demo) as well, so the line is
// a command that runs, then the command's use line. rest carries the
// arguments after the member (`add` has a destination). With no network named
// by member it is the empty string.
func swappedHint(dir, cmd, usage, network, member string, rest ...string) string {
	path, err := netfile.Find(dir, member)
	if err != nil {
		return ""
	}
	name := strings.TrimSuffix(filepath.Base(path), netfile.Ext)
	suggest := strings.Join(append([]string{cmd, name, network}, rest...), " ")
	return fmt.Sprintf(" (did you mean 'bssh %s'? usage: bssh %s %s)", suggest, cmd, usage)
}

// knownNetworks is the hint an unknown-network error carries.
func knownNetworks(dir string) string {
	paths, err := netfile.List(dir)
	if err != nil || len(paths) == 0 {
		return "create one with bssh new NAME"
	}
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = strings.TrimSuffix(filepath.Base(path), netfile.Ext)
	}
	return "known networks: " + strings.Join(names, ", ")
}

// memberOfNetworkHint names the network an argument is a member of, for the
// error when it is no network: `bssh alpha ls` read as a typo in a network
// name, while alpha is a machine of home. A leading /<member>/... path (#840:
// `bssh /router/uptime`) gets the same hint, naming the command that works,
// `bssh home /router/uptime`. A member name is only looked for among the
// networks whose file loaded. now, when not nil, adds what is known about the
// member right now (memberAnswer): a session run then says the machine is
// unreachable instead of only "not a network" (#1130), and the suggestion is
// then what to do once it answers, not a command that fails now (DM #1328),
// while join keeps the plain hint and dials nothing.
//
// The line is the member reading itself, not `no network NAME` first: a person
// reads "no network beta" and stops, and the sentence that helps (run it through
// home) was buried in parentheses (DM #1262). It is the whole error, as the
// machine reading already is (#1051).
//
// For a bare member name the suggested form is `cd /<member> && CMD`, not
// `/<member>/CMD`: a bare command word is no path at /<member>, so
// `bssh home "/alpha/uptime"` failed with "no program at /alpha/uptime"
// (DM #1147), while `cd /alpha` puts the shell where the bare name is
// looked up. A path the person typed is kept as it is: it names a program
// by its real path, which is what running a path means.
func memberOfNetworkHint(dir, arg string, now func(netfile.Machine) string) string {
	paths, err := netfile.List(dir)
	if err != nil {
		return ""
	}
	member, rest := arg, ""
	if strings.HasPrefix(arg, "/") {
		if name, tail, ok := strings.Cut(arg[1:], "/"); ok {
			member, rest = name, "/"+tail
		}
	}
	for _, path := range paths {
		n, err := netfile.Load(path)
		if err != nil {
			continue
		}
		for _, m := range n.Machines {
			if m.Name != member {
				continue
			}
			// state is show's own words, "(refused)" or a whole sentence
			// about a dead mount, so it is kept as given, after the command:
			// the member reading comes first (DM #1262) and the state is the
			// second question a person asks.
			state, known := "", false
			if now != nil {
				if s := now(m); s != "" {
					state, known = s, true
				}
			}
			run := fmt.Sprintf("run on it with 'bssh %s \"cd /%s && CMD\"' (/%s is its whole filesystem)", n.Name, member, member)
			lead := arg
			if rest != "" {
				run = fmt.Sprintf("run 'bssh %s /%s%s'", n.Name, member, rest)
				lead = member
			}
			switch {
			case !known || state == "reachable":
				return fmt.Sprintf("%s is a member of %s, not a network: %s", lead, n.Name, run)
			default:
				// The suggestion must not read as something that works now:
				// for an offline member it fails the moment it is typed (DM
				// #1328: "cd /beta && tail ..." was the advice, then beta
				// was offline). The state comes first and the run is what
				// to do once it answers.
				return fmt.Sprintf("%s is a member of %s, not a network: %s; once it answers, %s", lead, n.Name, state, run)
			}
		}
	}
	return ""
}

// colonHint is machineHint's reading of NETWORK:MACHINE, which bssh has no
// syntax for: a person coming from ssh's user@host, or the network:member
// form of tools around it, types `bssh home:beta uptime`. The plain machine
// line said "no machine home:beta in home (home has alpha, beta, ...)",
// denying a machine it then lists, and never said the colon is the problem
// (owner, #1315). So the line names the form that works on the member, and
// only when both halves are real: a network that exists and a member of it.
// Otherwise it falls back to the plain line, which still names the first
// network's machines.
func colonHint(dir, net, member string) string {
	if net == "" || member == "" {
		return ""
	}
	path, err := netfile.Find(dir, net)
	if err != nil {
		return ""
	}
	n, err := netfile.Load(path)
	if err != nil {
		return ""
	}
	for _, m := range n.Machines {
		if m.Name == member {
			return fmt.Sprintf("%s:%s is not a form bssh takes: run on the member with 'bssh %s \"cd /%s && CMD\"' (/%s is its whole filesystem)", net, member, n.Name, member, member)
		}
	}
	return ""
}

// machineHint says when an argument read as a network is not one but looks
// like a machine name (#892: `bssh nosuchmachine hostname` answered only "no
// network nosuchmachine", and #1008: the hint led with the network reading
// and named a network the person never typed). It never claims a name is a
// machine -- it cannot know every network's members -- so it says no machine
// is named so, and lists the machines of the first network, which is what a
// person checking a name needs. A bare name that names no network is the
// shape of `bssh MACHINE CMD`, so this is the hint to give; a path (home.net,
// ./x.net) is a network file, not a machine.
//
// #1051: the caller then said "no network nosuchmachine" in front of this
// hint, though home exists and only the machine name was wrong, and the
// trailing "known networks" list read as if a member were a network (the
// owner's `router` is a machine of home and also has a router.net). So the
// machine reading replaces the network reading, and names the other
// networks only when there are some the person might have meant.
//
// A member name that is also a network name never gets here (that network
// loads), and a member of a network gets memberOfNetworkHint's line instead,
// which names the network to run on.
func machineHint(dir, arg string) string {
	if strings.ContainsAny(arg, "/.") {
		return ""
	}
	if net, member, ok := strings.Cut(arg, ":"); ok {
		// Only a real network:member names the way in; anything else keeps
		// the plain machine line below.
		if line := colonHint(dir, net, member); line != "" {
			return line
		}
	}
	paths, err := netfile.List(dir)
	if err != nil || len(paths) == 0 {
		return ""
	}
	n, err := netfile.Load(paths[0])
	if err != nil {
		return fmt.Sprintf("no machine %s (bssh show NETWORK lists a network's machines, e.g. bssh show %s)", arg, strings.TrimSuffix(filepath.Base(paths[0]), netfile.Ext))
	}
	members := make(map[string]bool, len(n.Machines))
	var memberNames []string
	for _, m := range n.Machines {
		members[m.Name] = true
		memberNames = append(memberNames, m.Name)
	}
	line := fmt.Sprintf("no machine %s in %s (bssh show %s lists its machines)", arg, n.Name, n.Name)
	if len(memberNames) > 0 {
		line = fmt.Sprintf("no machine %s in %s (%s has %s; bssh show %s lists them)", arg, n.Name, n.Name, strings.Join(memberNames, ", "), n.Name)
	}
	// A word one typo from a command is read as that command first: `bssh
	// shwo home` (#1139) got only "no machine shwo", which blames the
	// machine when the command was the typo. The machine reading stays,
	// after the suggested command.
	if near := netfile.NearName(arg, commands); near != "" {
		line = fmt.Sprintf("did you mean 'bssh %s'? %s", near, line)
	}
	// A network whose name is also a member of the first one (the owner's
	// router) is not somewhere the machine could be: a person reads
	// "other networks: router" as "maybe it is in the router network".
	var others []string
	for _, path := range paths[1:] {
		name := strings.TrimSuffix(filepath.Base(path), netfile.Ext)
		if !members[name] {
			others = append(others, name)
		}
	}
	if len(others) > 0 {
		line += "; other networks: " + strings.Join(others, ", ")
	}
	return line
}

// configDirMovedHint explains a network found in the default config directory
// but not in the one BSSH_CONFIG_DIR names (DM #1175: with it set to a scratch
// dir, `bssh home ...` said only "no machine home in demo", never mentioning
// the directory that made home vanish). Empty when no env override is set, the
// dirs coincide, or the name is in neither.
func configDirMovedHint(dir, arg string) string {
	env := os.Getenv("BSSH_CONFIG_DIR")
	if env == "" {
		return ""
	}
	def, err := netfile.DefaultConfigDir()
	if err != nil || def == dir {
		return ""
	}
	path, err := netfile.Find(def, arg)
	if err != nil {
		return ""
	}
	return fmt.Sprintf(" (%s is not in %s, where BSSH_CONFIG_DIR=%s sends the lookup, but it is %s: unset BSSH_CONFIG_DIR to use it)", arg, dir, env, path)
}

// loadNetwork loads the network a person named: home, home.net or a path.
func loadNetwork(arg string, now func(netfile.Machine) string) (*netfile.Network, error) {
	dir, err := netfile.ConfigDir()
	if err != nil {
		return nil, err
	}
	path, err := netfile.Find(dir, arg)
	if errors.Is(err, os.ErrNotExist) {
		// The member reading is the whole error, as the machine reading is:
		// "no network beta" in front of it made a person stop (DM #1262).
		if hint := memberOfNetworkHint(dir, arg, now); hint != "" {
			return nil, errors.New(hint)
		}
		if moved := configDirMovedHint(dir, arg); moved != "" {
			return nil, fmt.Errorf("no network %s%s; %s", arg, moved, knownNetworks(dir))
		}
		if strings.HasPrefix(arg, "-") {
			// A dash-leading word is a flag from ssh's habits, not a network
			// or a machine: `bssh -c 'echo hi'` is a shell command line
			// without the shell (91 runs read "no machine is named -c").
			// Name the form that runs it. --help and -h are the help flag
			// everywhere else (DM #1182: the owner typed `bssh show --help`
			// twice, and got "no network --help; known networks: ..."):
			// point at the command that prints the usage.
			if arg == "-h" || arg == "--help" {
				return nil, fmt.Errorf("no network %s (%s is the help flag, not a network: bssh help prints every command, and bssh COMMAND --help its flags); %s", arg, arg, knownNetworks(dir))
			}
			// -L, -R and -D are ssh's port forwarding flags: bssh has none,
			// and sh has no -L either, so naming `sh -L "..."` named a
			// command that fails (DM #1344). The attached spec
			// (-L8080:host:80) is the same flag.
			if session.ForwardFlag(arg) {
				return nil, fmt.Errorf("no network %s (%s is not a network: bssh has no port forwarding, and %s is ssh's flag, not a shell's; bssh takes a network name first, and its own flags come before it: bssh --help); %s", arg, arg, arg[:2], knownNetworks(dir))
			}
			// After the network the words are the shell's line, so the form
			// that runs any dash word is the program with it, quoted. sh has
			// -c and not -L: only for -c is `sh WORD` also worth naming.
			form := "bssh NETWORK 'PROGRAM " + arg + " ...'"
			if arg == "-c" {
				form = "bssh NETWORK 'sh -c \"...\"'"
			}
			hint := fmt.Sprintf(" (%s is not a network: bssh takes a network name first, and for a shell command line use %s; bssh's own flags come before the network, e.g. bssh --help, bssh --version)", arg, form)
			return nil, fmt.Errorf("no network %s%s; %s", arg, hint, knownNetworks(dir))
		}
		// A bare name that is no network is read as a machine next (#1051:
		// "no network nosuchmachine" when home exists and only the machine
		// was wrong); the machine reading names the networks itself.
		if line := machineHint(dir, arg); line != "" {
			return nil, errors.New(line)
		}
		return nil, fmt.Errorf("no network %s; %s", arg, knownNetworks(dir))
	}
	if err != nil {
		return nil, err
	}
	return netfile.Load(path)
}

// runShow prints a network: its file, then each machine in lookup order, or
// every network's file when no argument is given.
func runShow(r *run, args []string) error {
	dir, err := netfile.ConfigDir()
	if err != nil {
		return err
	}
	if len(args) == 0 {
		paths, err := netfile.List(dir)
		if err != nil {
			return err
		}
		for _, path := range paths {
			fmt.Println(path)
		}
		if len(paths) == 0 {
			fmt.Fprintf(r.stderr(), "no networks in %s\n", dir)
		}
		return nil
	}
	if len(args) > 1 {
		// A dash-leading word is a flag from ssh's habits, not a second
		// network: `bssh show -c foo` (the owner's 7 runs) said only the
		// argument count. -h/--help already print the usage; any other flag
		// is named with the command that lists them.
		for _, a := range args {
			if strings.HasPrefix(a, "-") && a != "-" {
				return fmt.Errorf("show: no flag %s (show takes only an optional NETWORK; bssh help lists the commands, and bssh usage --help its flags)", a)
			}
		}
		return fmt.Errorf("show: want at most one network, got %d arguments", len(args))
	}
	path, err := netfile.Find(dir, args[0])
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("no network %s; %s", args[0], knownNetworks(dir))
	}
	if err != nil {
		return err
	}
	n, err := netfile.Load(path)
	if err != nil {
		return err
	}
	fmt.Printf("%s: %s\n", n.Name, path)
	r.net = n.Name
	for _, m := range n.Machines {
		r.members = append(r.members, m.Name)
	}
	// Every member is checked at once and each check is bounded by showWait:
	// a member that does not answer costs that bound and no more, however
	// many members there are (the owner saw `bssh show home` take 10 s with
	// one member unreachable). The joined check and the light member's
	// answer test run together, since both ask the same question of ssh.
	ctx, cancel := context.WithTimeout(context.Background(), showWait)
	defer cancel()
	njoined := len(n.Machines)
	joinedErrs := make([]error, njoined)
	answers := make([]string, njoined)
	// probes[i] is what a plain `true` on m said, for a member whose join
	// check failed for a reason that is not recognisably ssh's: the check's
	// error alone does not say whether anything connected (this wake's ssh is a
	// policy shim, #1067), and a session decides the same state with its own
	// probe, not with the join error. nil means m answered.
	probes := make([]error, njoined)
	var wg sync.WaitGroup
	for i, m := range n.Machines {
		wg.Add(1)
		go func(i int, m netfile.Machine) {
			defer wg.Done()
			if m.Light() {
				answers[i] = answerState(ctx, m, showWait)
				return
			}
			probe := make(chan error, 1)
			go func() {
				_, err := join.SSHWithin(m, showWait)(ctx, "", "true")
				probe <- err
			}()
			// The whole network goes to checkJoined, not just m: it asks each
			// member for every other member's /<name>, and with one member
			// alone it asked m about itself, which join never creates on the
			// machine it names (#843: show said "joined" for a network every
			// command refused). It is one check for the network: every member's
			// line reads the same missing list, as the session's own preflight
			// would. A member that does not answer is cut by ssh's own
			// ConnectTimeout, so an unreachable one costs showWait and no more.
			// The closure must run on the member CheckJoined asks about:
			// capturing the outer m ran every member's script on one machine,
			// so each line listed all members' missing /<name> entries
			// (message #1144: one member lacked one /<name>, and every
			// line listed it).
			if err := session.CheckJoined(ctx, n, func(mem netfile.Machine) join.Runner { return join.SSHWithin(mem, showWait) }); err != nil {
				joinedErrs[i] = err
			}
			probes[i] = <-probe
		}(i, m)
	}
	wg.Wait()
	answered := answeredMembers(n, probes)
	// The joined check is what makes "reachable" a claim: a member whose
	// check got no answer is called unreachable with ssh's reason, and its
	// joined question is left as not checked; one that answered but lacks a
	// /<name> is called not joined with what to run (row 7.1 asks for both
	// facts per member; #843 saw "joined" claimed for a network every
	// command refused).
	for i, m := range n.Machines {
		fmt.Printf("  %d. %s (%s)\n", i+1, m.Name, memberLine(n.Name, m, joinedErrs[i], answers[i], probes[i], answered))
	}

	if sessions := session.Sessions(n.Name); len(sessions) == 0 {
		fmt.Println("  sessions: none open")
	} else {
		fmt.Printf("  sessions: %d open\n", len(sessions))
		for _, s := range sessions {
			fmt.Printf("    session %d, since %s, on %s\n", s.PID, s.Since.Local().Format(time.RFC3339), s.TTY)
		}
	}
	return nil
}

// showWait bounds each check `bssh show` makes of a member. It is short
// because show only asks whether a member answers: the owner expected about
// two seconds for the whole listing.
const showWait = 2 * time.Second

// answeredMembers is which members a plain command reached, by name, every
// member present: the local one always (there is no connection to fail), the
// others when their probe returned nil. false is a member that did not answer,
// not an unknown one, so a caller can tell "it did not answer" from "nobody
// asked". A line that names a join for a member that does not answer would
// send the reader to a command that fails too (#1288).
func answeredMembers(n *netfile.Network, probes []error) map[string]bool {
	answered := make(map[string]bool, len(n.Machines))
	for i, m := range n.Machines {
		answered[m.Name] = m.Local() || probes[i] == nil
	}
	return answered
}

// memberLine is one member's state as `bssh show` prints it, inside its
// parentheses: where it is, whether it answers, and whether it is joined.
// joinedErr is what the joined check found: nil when every member is joined,
// the network's missing names (not joined, with what to run), or a failed
// check (row 7.1 asks for both facts, kept apart). The check is for the whole
// network, so its failure may be another member's. A failed check that was a
// connection gets ssh's own short reason and says the joined question was
// left unanswered rather than calling it "not joined" -- but only when
// probeErr is set too, meaning m did not answer a plain command either (#1186:
// under `env -i` the local member was called unreachable because the gamma
// timed out). Any other failure is printed as the check worded it, since it
// knows what to do (a dead mount names the unmount); with probeErr set it is
// the probe's reason instead, nothing having connected, whatever the check's
// error looked like (a policy shim's refusal, #1067). answer is what
// answerState found for a light member.
//
// A member's line and a command's line are one state in two words (#1048):
// show checks with a 2 s bound and says `unreachable (timed out)`, while a
// command dials on its own and says `<name> is offline`. `unreachable` is
// show's word for "the check got no answer", which is exactly what a command
// then reports as offline; both name the member as left out.
func memberLine(netName string, m netfile.Machine, joinedErr error, answer string, probeErr error, answered map[string]bool) string {
	where := "ssh " + m.Host
	state, joinedState := "reachable", "joined"
	switch {
	case m.Local():
		where = "local, this machine is " + localHostName()
	case m.Light():
		where = "light, ssh " + m.Host + ", read-only"
		if m.ADB != "" {
			where = "light, adb " + m.ADB + ", read-only"
		}
		joinedState = "never joined"
		state = answer
	}
	if m.Light() {
		return where + "; " + state + ", " + joinedState + showLeftover(m, state != "reachable")
	}
	var notJoined *session.NotJoinedError
	switch {
	case errors.As(joinedErr, &notJoined):
		joinedState = "not joined: " + strings.Join(notJoined.Missing, ", ") + " missing; run " + session.JoinHint(notJoined.Network) + session.JoinNote()
	case joinedErr != nil:
		// The joined check is for the whole network and returns its first
		// failure, which may be another member's: its words cannot say why
		// this member did not answer. m's own plain probe is the direct
		// answer, and it is the only source of the reason -- the check may
		// be cut by show's bound on one run ("no answer within 2s") and be
		// refused at once on the next ("refused") for the same machine
		// (#1203: one member's reason changed between two runs a minute apart).
		// A nil probeErr means m answered, and then the check's line is
		// kept as text, not as m's state (#1186: under `env -i` the local
		// member was called unreachable because the gamma timed out).
		if probeErr == nil {
			joinedState = "joined not checked"
			// The check is the whole network's and may have failed on a
			// member that does not answer: that member's own line already
			// says why, so its reason is not repeated here (#1338:
			// alpha's line read "checking gamma: gamma does not answer"
			// while gamma's line said it was unreachable).
			if text := joinedText(joinedErr, answered); text != "" {
				joinedState += ": " + text
			}
			break
		}
		state = "unreachable (" + sshReason(context.Background(), m, probeErr) + ")"
		joinedState = "joined not checked"
	case m.Local() && !ownNameLinked("", m.Name):
		// The check needs no /<own name> on the driver (it is / once join
		// makes the link, and nothing is mounted), so a session can run
		// while it is absent -- but `cd /<own name>` then fails, and
		// "joined" would promise it (#862). A link to / is all that is
		// asked: a directory of that name is not the machine.
		//
		// Commands that stay off /<own name> do run, so the line must not
		// read as a refusal (#1086: one-member scratch network, "show" said
		// "not joined" while `bssh demo2 true` was rc 0) -- but a path under
		// /<own name> fails (#1101: `bssh demo2 cat /me/etc/hostname` was
		// rc 1 while the line said "commands run"). It keeps the missing
		// entry and the command, and says exactly what still works.
		joinedState = "not joined: /" + m.Name + " missing, but commands that stay off /" + m.Name +
			" run; run " + session.JoinHint(netName) + " for `cd /" + m.Name + "`" + session.JoinNote()
	}
	line := where + "; " + state + ", " + joinedState
	return line + showLeftover(m, state != "reachable")
}

// showLeftover names a /<name> that is a plain directory rather than the
// member's mount: the state words above are about the machine, and this is
// about what a path there really serves (DM #1226). unreachable is the state
// just printed: a member that does not answer cannot be mounted over, so the
// leftover sentence must not offer that session (DM #1257).
func showLeftover(m netfile.Machine, unreachable bool) string {
	if l := session.Leftover(m.Name, unreachable); l != "" {
		return "; " + l
	}
	return ""
}

// withoutExitStatus drops a trailing ": exit status N" from a check's error:
// the number is what bssh exits with, not what the person reads. The rest of
// the line is kept as given.
func withoutExitStatus(msg string) string {
	if i := strings.LastIndex(msg, ": exit status "); i >= 0 {
		return msg[:i]
	}
	return msg
}

// joinedText is a failed joined check in one readable line. A check cut by
// show's bound (the context's deadline, then ssh killed) is said as that, not
// as Go's chain of error text (#1186: "gamma: : context deadline exceeded:
// signal: killed"), and keeps the member it was checking ("checking gamma:" is
// the check's own prefix); anything else keeps the check's own words.
// answered says which members a plain command reached: a join is named only
// for one of those, since on a member that does not answer it would fail too
// (#1288). For the same reason a failed check's reason is dropped when it
// names a member that did not answer -- that member's own line says why --
// and the line keeps the bare "joined not checked" (#1338). A failure that
// names no member (a dead mount) is kept as given.
func joinedText(err error, answered map[string]bool) string {
	msg := withoutExitStatus(err.Error())
	if rest, ok := strings.CutPrefix(msg, "checking "); ok {
		if name, _, ok := strings.Cut(rest, ":"); ok {
			if reached, member := answered[name]; member && !reached {
				return ""
			}
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		name, rest, _ := strings.Cut(strings.TrimPrefix(msg, "checking "), ":")
		if rest != "" {
			msg = "checking " + name + ":"
		}
		return msg + " no answer within " + strconv.Itoa(int(showWait/time.Second)) + "s"
	}
	if name, rest, ok := strings.Cut(strings.TrimPrefix(msg, "checking "), ": "); ok && strings.HasPrefix(rest, name+": refused:") {
		// ssh was refused before it ran (a policy shim, #1206): the member
		// was never asked, so its key is not known to be refused. The
		// shim's own words are about the environment that runs bssh, not
		// about the member, and a person cannot act on them.
		if answered[name] {
			// A join can reach it: name the one thing that helps.
			return "checking " + name + ": ssh was refused before it ran; run bssh join " + name + " there" + session.JoinNote()
		}
		// A join cannot reach it either, so it is not offered: say it does
		// not answer and whose move it is when the person has none. An
		// unknown member (absent from answered) is not claimed to answer.
		return "checking " + name + ": " + name + " does not answer (ssh was refused before it ran)"
	}
	return msg
}

// localHostName is what this machine calls itself, for the local member's
// line: the member's name in the network file is the owner's word for it
// (alpha-host), and the host's own name (uname -n) is what every command and
// the router's sshd report -- the novice could not map "alpha-host (local)" to
// the "alpha-host" a command printed and asked which host a line came from
// (#1043). An unknown name is said as such rather than guessed.
func localHostName() string {
	name, err := os.Hostname()
	if err != nil {
		return "this machine"
	}
	return name
}

// ownNameLinked reports whether /<name> on this machine is join's own-name
// link to / (design.md, "Own name"), which is what makes `cd /<name>` stand on
// the machine. Any other file of that name is not it; an ordinary directory
// there is some other tree or a mount point. The link must resolve to /, not
// only read as it: "/no-such-prefix/.." cleans to / but cd through it fails.
// root is "" in a run, a directory in a test.
func ownNameLinked(root, name string) bool {
	p := root + "/" + name
	if target, err := os.Readlink(p); err != nil || filepath.Clean(target) != "/" {
		return false
	}
	resolved, err := filepath.EvalSymlinks(p)
	return err == nil && resolved == "/"
}

// answerState says whether a light member answers now, in one word: for adb it
// is the device's state as adb reports it, for ssh a connection test bounded by
// wait. A member that does not answer is not an error here: `bssh show` still
// lists it, and the session leaves it out like an offline member.
//
// A failed test says why, in ssh's own short words (refused, timed out,
// permission denied): "unreachable" alone read as "down" while the same machine
// ran commands fine, and left nothing to act on (#799).
func answerState(ctx context.Context, m netfile.Machine, wait time.Duration) string {
	// A mount left at /<name> is checked before the dial, as a session does
	// (session.mountLazy): when it is dead, "unreachable" is the wrong
	// story whatever ssh says, and the fix is to unmount, not to reach the
	// machine. #1177: /router was a dead mount while show called router
	// "unreachable (refused), never joined" and never named the mount.
	if dead := deadMountAt("/" + m.Name); dead != "" {
		return dead
	}
	if m.ADB != "" {
		if _, err := exec.LookPath("adb"); err != nil {
			return "unknown, adb is not installed"
		}
		cmd := exec.CommandContext(ctx, "adb", "-s", m.ADB, "get-state")
		out, err := cmd.CombinedOutput()
		state := strings.TrimSpace(string(out))
		if err != nil {
			return "does not answer: adb " + m.ADB + ": " + state
		}
		return "answers (" + state + ")"
	}
	if _, err := join.SSHWithin(m, wait)(ctx, "", "true"); err != nil {
		return "unreachable (" + sshReason(ctx, m, err) + ")"
	}
	return "reachable"
}

// deadMountAt is session.DeadMount, a variable so a test can pin that a dead
// mount wins over the dial without needing a real dead mount at /<name>.
var deadMountAt = session.DeadMount

// memberAnswer is what a session run's member hint says about a member before
// it refuses the name as a network: the same words `bssh show` uses for that
// member (unreachable with ssh's reason, or reachable), bounded by showWait so
// a sleeping machine costs a couple of seconds and no more. A local member is
// not dialed: it is this machine, so there is nothing to be offline.
// #1130: `bssh beta hostname` said only that beta is "not a network" while
// `bssh show home` called it unreachable and `bssh home /beta/...` said it is
// offline: a beginner reads "not a network" as "no such machine".
func memberAnswer(m netfile.Machine) string {
	if m.Local() {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), showWait)
	defer cancel()
	return answerState(ctx, m, showWait)
}

// sshFailures is ssh's own words for a failed connection and the short reason
// `bssh show` prints for them.
var sshFailures = []struct{ ssh, reason string }{
	{"Connection refused", "refused"},
	{"Connection timed out", "timed out"},
	{"Permission denied", "permission denied, the key was refused"},
	{"Could not resolve hostname", "unknown host name"},
	{"No route to host", "no route to host"},
	{"Network is unreachable", "no route to host"},
	// Key exchange, host key or cipher agreed on by no algorithm: an old
	// member (macOS 10.13 offers only diffie-hellman-group1-sha1 and ssh-rsa)
	// meeting a newer ssh. It is the connection, said in ssh's own words.
	{"Unable to negotiate with", "cannot agree on key exchange, host key or cipher"},
}

// sshReason is a failed ssh test in a few words: whether it was cut by the
// show bound, else ssh's own words without the member name bssh puts in
// front. A known failure gets the one phrase that names it; anything else is
// kept as ssh said it, since that is the only evidence there is.
func sshReason(ctx context.Context, m netfile.Machine, err error) string {
	if ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) {
		return "no answer within " + strconv.Itoa(int(showWait/time.Second)) + "s"
	}
	if reason, connection := sshFailedReason(err); connection {
		if reason == "permission denied, the key was refused" {
			return reason + "; run bssh join " + m.Name
		}
		return reason
	}
	_, msg, _ := strings.Cut(err.Error(), ": ")
	if first, _, _ := strings.Cut(msg, ": "); first != "" {
		// One line inside the parentheses: ssh's text can run on, and the
		// listing is one line per member.
		return first
	}
	return "no reason given"
}

// sshFailedReason is a failed connection in show's few words, and whether the
// failure was the connection at all. A dead mount's stat error, a refused join
// script and the like are not the connection -- the member answered -- and the
// caller prints the check's own line for those, which says what to do.
func sshFailedReason(err error) (reason string, connection bool) {
	// ssh's phrases are matched on the whole message, not the part after the
	// member name: "ssh: connect to host ...: Network is unreachable" has its
	// own ": " inside it, and cutting at the first one hid the phrase (#1061).
	msg := err.Error()
	for _, known := range sshFailures {
		if strings.Contains(msg, known.ssh) {
			return known.reason, true
		}
	}
	// ssh's own "ssh: connect to host ..." and "kex_exchange_identification"
	// lines are the connection; a local error (stat, a script's exit) is not.
	for _, start := range []string{"ssh: ", "kex_"} {
		i := strings.Index(msg, start)
		if i < 0 || (i > 0 && !strings.HasSuffix(msg[:i], ": ")) {
			continue
		}
		first, _, _ := strings.Cut(msg[i:], ": ")
		return first, true
	}
	return "", false
}

// noJoinFromWake refuses the commands that change a network or a member
// when bssh runs from a mind's wake, where a small model could otherwise run
// join on the owner's real machines: join needs admin rights and a password,
// and is the owner's act. The wake units set BSSH_NO_JOIN=1. It is a refusal
// of the command itself: one plain line, and exit 2 like a usage error.
//
// The wake sets BSSH_CONFIG_DIR to a scratch directory, so building a test
// network there is harmless and allowed: only a command whose network resolves
// outside that directory, or join itself, is refused. A network named by path
// (./home.net) counts as outside it.
func noJoinFromWake(r *run, cmd string, args []string) error {
	if os.Getenv("BSSH_NO_JOIN") == "" {
		return nil
	}
	scratch := os.Getenv("BSSH_CONFIG_DIR")
	if !scratchInside(scratch, cmd, args) {
		fmt.Fprintf(r.stderr(), "bssh: %s changes a network or a machine and is not allowed from a mind's wake (BSSH_NO_JOIN=1); ask the owner to run bssh %s\n", cmd, cmd)
		return session.ExitStatus(2)
	}
	return nil
}

// scratchInside reports whether cmd acts only on networks inside a scratch
// config directory the wake gave bssh: BSSH_CONFIG_DIR set to somewhere other
// than the owner's default config dir. join always touches machines, so it is
// never inside. new creates its file in dir. add edits a network dir resolves: a
// bare name is looked up there, a path is used as given and counts only if it is
// inside dir.
func scratchInside(dir, cmd string, args []string) bool {
	if dir == "" || cmd == "join" {
		return false
	}
	if def, err := netfile.DefaultConfigDir(); err != nil || sameDir(dir, def) {
		return false
	}
	if cmd == "new" {
		return true
	}
	// add NETWORK MEMBER DESTINATION
	if len(args) == 0 {
		return false
	}
	path := args[0]
	if !strings.ContainsRune(path, '/') {
		path = filepath.Join(dir, path)
	}
	if filepath.Ext(path) == "" {
		path += netfile.Ext
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return false
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	return within(absDir, absPath)
}

// sameDir: two paths name the same directory, also through a symlink.
func sameDir(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	if absA == absB {
		return true
	}
	// A scratch dir that is a symlink to the owner's config dir is the
	// owner's dir: compare where they really point.
	realA, errA := filepath.EvalSymlinks(absA)
	realB, errB := filepath.EvalSymlinks(absB)
	return errA == nil && errB == nil && realA == realB
}

// within: path is dir itself or somewhere under it, also when a symlink in
// either is followed: a network file linked out of the scratch dir is not
// inside it.
func within(dir, path string) bool {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func runJoin(r *run, args []string) error {
	fs := flag.NewFlagSet("join", flag.ContinueOnError)
	useSudo := fs.Bool("sudo", false, "ask for admin rights with sudo (default when not root)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() != 1 {
		return fmt.Errorf("join: want exactly one network file, got %d arguments", fs.NArg())
	}
	n, err := loadNetwork(fs.Arg(0), nil)
	if err != nil {
		return err
	}
	r.net = n.Name
	// BSSH_SKIP leaves members out of this join and the session, for
	// software that has no business on a phone or router (row 10.4).
	skip := os.Getenv("BSSH_SKIP")
	opts := join.Options{UseSudo: *useSudo, Log: r.stderr(), Skip: skip}
	if !*useSudo && os.Geteuid() != 0 {
		opts.UseSudo = true
	}
	if err := join.Join(context.Background(), n, opts); err != nil {
		return err
	}
	skipped, _ := n.ApplySkip(skip)
	skipSet := map[string]bool{}
	for _, name := range skipped {
		skipSet[name] = true
	}
	var joined []string
	for _, m := range n.Machines {
		if !skipSet[m.Name] {
			joined = append(joined, m.Name)
		}
	}
	r.members = joined
	fmt.Printf("joined %s: %s\n", n.Name, strings.Join(joined, " "))
	return nil
}

func runSession(ctx context.Context, r *run, netPath string, args []string) error {
	n, err := loadNetwork(netPath, memberAnswer)
	if err != nil {
		return err
	}
	r.net = n.Name
	names := make([]string, len(n.Machines))
	for i, m := range n.Machines {
		names[i] = m.Name
	}
	r.members = names
	opts := session.Options{Err: r.stderr(), Log: r.stderr(), Skip: os.Getenv("BSSH_SKIP")}
	// Drop one leading "--", as ssh does: `bssh home -- sh -c ...` must not
	// run a command named "--".
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) > 0 {
		if isScriptFile(args[0]) {
			opts.Script = args[0]
			opts.Args = args[1:]
		} else {
			opts.Command = strings.Join(args, " ")
			opts.JoinedArgs = len(args)
		}
	}
	// A network whose name is also a member's (router.net holds router) reads
	// as "run this on router": a bare command runs there, in that member's
	// shell, and exits with its status -- as `cd /router && CMD` would, and
	// as ssh to router would (#1304: it ran on the driver, printed the
	// driver's syslog, and exited 0, so the owner read it as router's).
	// Unless the line already stands on the member (cd /<name>, a
	// /<name>/... path) -- then it was meant, and runs as typed. Only a whole
	// path word counts: a mere mention (http://router/, /routerx,
	// /router-old) is not the member's tree, and routing it is what keeps
	// the driver's answer from being read as the member's.
	//
	// Not when that member is this machine (`router local` in the file): its
	// shell is this shell -- /<own name> is / -- so there is nothing to route
	// to, and `hostname` is router's own answer (DM #1265).
	if m, ok := memberOf(n, n.Name); opts.Command != "" && ok && !m.Local() && !standsOnMember(opts.Command, n.Name) {
		opts.Command = "cd /" + n.Name + " && " + opts.Command
	}
	return session.Run(ctx, n, opts)
}

// memberOf returns the member of n named name.
func memberOf(n *netfile.Network, name string) (netfile.Machine, bool) {
	for _, m := range n.Machines {
		if m.Name == name {
			return m, true
		}
	}
	return netfile.Machine{}, false
}

// standsOnMember reports whether line already stands on member name's tree:
// a word that is /<name> or starts with /<name>/ -- `cd /router`, `cat
// /router/etc/hostname`, `/router/bin/ls`. A word that merely contains the
// name is not its tree: `http://router/...`, `/routerx`, `/router-old` are
// the driver's own text, and treating them as the member's ran the command
// here and printed this machine's answer as the member's (#1304).
func standsOnMember(line, name string) bool {
	for _, f := range strings.Fields(line) {
		f = strings.Trim(f, `"'`)
		if f == "/"+name || strings.HasPrefix(f, "/"+name+"/") {
			return true
		}
	}
	return false
}

// isScriptFile reports whether path is a file sh would run as a script: a
// regular text file (no NUL in its first block -- a shebang program, or a
// script without one, as `sh FILE` runs). Anything else -- a binary program
// such as /bin/uptime, a directory, a missing path -- is a command word, as
// with ssh: reading a binary as a script fails on its first non-UTF-8 byte
// instead of running it. Being executable does not make a file a script.
func isScriptFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	return isTextFile(path)
}

// isTextFile reports whether path is text sh can read as a program: no NUL
// byte (the test grep and file use) and valid UTF-8, which the shell parser
// needs over the whole file. A NUL-free binary would otherwise be read as a
// script and fail at its first non-UTF-8 byte, mid-file, instead of running as
// a command word. The file is streamed in chunks, so a large one costs no more
// memory than a small one, and the first bad byte ends the read.
func isTextFile(path string) bool {
	f, err := os.Open(path) //nolint:gosec // the path the user typed
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	buf := make([]byte, 32<<10)
	// keep is the incomplete rune (or invalid bytes) at the end of the last
	// chunk: a chunk may end inside a rune, and that is not invalid text.
	var keep []byte
	for {
		n, err := f.Read(buf)
		chunk := append(keep, buf[:n]...) //nolint:gocritic // a fresh slice per chunk
		if bytes.IndexByte(chunk, 0) >= 0 {
			return false
		}
		keep = nil
		rest := chunk
		for len(rest) > 0 {
			r, size := utf8.DecodeRune(rest)
			if r == utf8.RuneError && size == 1 {
				// Either a bad byte or a rune cut by the chunk end: a
				// tail shorter than a full rune may still complete.
				if err == nil && len(rest) < utf8.UTFMax {
					keep = append([]byte(nil), rest...)
					break
				}
				return false
			}
			rest = rest[size:]
		}
		if err != nil {
			return err == io.EOF && len(keep) == 0
		}
	}
}
