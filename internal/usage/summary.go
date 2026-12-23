package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"
)

// maxLine is the longest log line ReadLog accepts: a record is a few hundred
// bytes, so anything near this is a damaged file, not a record.
const maxLine = 64 * 1024

// DayCount is one day of runs.
type DayCount struct {
	Day    string // 2006-01-02, UTC
	Runs   int
	Failed int
}

// ErrorCount is one first-error line, how often it happened, and one command
// that got it.
type ErrorCount struct {
	Err     string
	Count   int
	Example string
}

// RunRef is one run in the slowest list, or one recent run in the last list.
type RunRef struct {
	Who    string // as the who line prints it: terminal, service or program
	Cmd    string
	Millis int64
	When   time.Time
	RC     int
	// Err is the run's first error, as the log kept it: only the last list
	// shows it, so a failed row says why and not only its exit code.
	Err string
}

// WhoCount is one kind of caller (terminal, service or program), as the who
// line prints it.
type WhoCount struct {
	Who  string
	Runs int
}

// Report is what `bssh usage` says about a span of the log.
type Report struct {
	Since    time.Time // zero: the whole log
	Runs     int
	Failed   int
	Days     []DayCount   // newest day first
	Errors   []ErrorCount // most common first
	Slowest  []RunRef     // slowest first, at most slowestShown
	Who      []WhoCount   // terminal, service, program
	Last     []RunRef     // newest first, only when lastN was asked for
	Empty    string       // why the span has no runs, when the log itself was not empty
	Bad      int          // lines that were not a whole record
	LastOnly bool         // keep only the last list, when --last was the only flag
}

const (
	slowestShown = 5
	exampleShown = 60 // the longest example command a summary keeps
	lastShown    = 10 // recent runs kept when --last asks for all
	errorsShown  = 20 // distinct errors listed before the rest are summed up
)

// LastShown is how many recent runs `bssh usage --last 0` lists.
func LastShown() int { return lastShown }

// ReadLog reads the log at path into entries: one per whole record, in file
// order. A line that is not a whole record (a cut or foreign line) is counted
// in bad and skipped, never fatal. A missing file is an empty log, not an
// error; any other read error is returned.
func ReadLog(path string) (entries []Entry, bad int, err error) {
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, 0, nil
	}
	if err != nil {
		return nil, 0, err
	}
	defer f.Close() //nolint:errcheck // read-only
	// Read whole lines however long they are: a line over maxLine is damage
	// and is counted and skipped below, but the records after it must still
	// read. bufio.Scanner would stop at the first one.
	r := bufio.NewReaderSize(f, maxLine)
	for {
		line, tooLong, rerr := readLine(r)
		if errors.Is(rerr, io.EOF) {
			return entries, bad, nil
		}
		if rerr != nil {
			return entries, bad, rerr
		}
		var rec record
		if tooLong || json.Unmarshal(line, &rec) != nil {
			bad++
			continue
		}
		ts, perr := time.Parse(time.RFC3339, rec.Time)
		if perr != nil {
			bad++
			continue
		}
		entries = append(entries, Entry{
			When:    ts,
			Who:     rec.Who,
			Net:     rec.Net,
			Cmd:     rec.Cmd,
			RC:      rec.RC,
			Elapsed: time.Duration(rec.Millis) * time.Millisecond,
			Err:     rec.Err,
			Members: rec.Members,
		})
	}
}

// readLine reads one line from r without its newline, however long it is.
// tooLong reports a line over maxLine: the rest of it is read and dropped so
// the next line still reads. err is io.EOF only when nothing was left.
func readLine(r *bufio.Reader) (line []byte, tooLong bool, err error) {
	for {
		chunk, rerr := r.ReadSlice('\n')
		if !tooLong {
			if len(line)+len(chunk) > maxLine {
				tooLong, line = true, nil
			} else {
				line = append(line, chunk...)
			}
		}
		switch {
		case rerr == nil:
		case errors.Is(rerr, bufio.ErrBufferFull):
			continue
		case errors.Is(rerr, io.EOF):
			if len(line) == 0 && !tooLong {
				return nil, false, io.EOF
			}
		default:
			return line, tooLong, rerr
		}
		if tooLong {
			return nil, true, nil
		}
		return bytes.TrimSuffix(line, []byte("\n")), false, nil
	}
}

// Summarize counts the runs of entries whose start is after since (all of
// them when since is zero) and whose caller is only (every caller when only
// is empty, as whoWord names them), and keeps the lastN newest of those runs
// in Last (none when lastN is 0). since keeps the last list to the same span
// as the counts: a run outside it is not one of "the runs" the summary is
// about, so --since and --last together never disagree on which runs are in
// the span. only does the same for a caller: every section is about the kept
// runs, so `--only program` lists no terminal run and its who line counts
// one caller.
func Summarize(entries []Entry, since time.Time, lastN int, only string) Report {
	r := Report{Since: since}
	days := map[string]*DayCount{}
	errs := map[string]*ErrorCount{}
	whoS := map[string]int{}
	var slowest []RunRef
	for _, e := range entries {
		if !inSpan(e, since, only) {
			continue
		}
		r.Runs++
		failed := e.RC != 0
		if failed {
			r.Failed++
		}
		day := e.When.UTC().Format("2006-01-02")
		d := days[day]
		if d == nil {
			d = &DayCount{Day: day}
			days[day] = d
		}
		d.Runs++
		if failed {
			d.Failed++
		}
		if e.Err != "" {
			// A field is free text (a member's error can carry a newline):
			// one error is one row, so it is keyed and shown on one line.
			err := shortLine(e.Err)
			ec := errs[err]
			if ec == nil {
				ec = &ErrorCount{Err: err}
				errs[err] = ec
			}
			ec.Count++
			if ec.Example == "" {
				ec.Example = shortCmd(e.Cmd)
			}
		}
		whoS[e.Who]++
		// A slowest row says what ran, when, by whom and how it ended: a
		// session that sat open for 28 hours is one row of "home", and the
		// duration alone cannot tell it from a hung command (#1236).
		slowest = append(slowest, RunRef{Who: whoWord(e.Who), Cmd: shortCmd(e.Cmd), Millis: e.Elapsed.Milliseconds(), When: e.When, RC: e.RC})
		if lastN > 0 {
			// The end of a long command says what failed (the script or
			// its argument), the start only where it ran: keep the end.
			r.Last = append(r.Last, RunRef{Who: whoWord(e.Who), Cmd: tailCmd(e.Cmd), Millis: e.Elapsed.Milliseconds(), When: e.When, RC: e.RC, Err: e.Err})
		}
	}

	for _, d := range days {
		r.Days = append(r.Days, *d)
	}
	sort.Slice(r.Days, func(i, j int) bool { return r.Days[i].Day > r.Days[j].Day })
	for _, ec := range errs {
		r.Errors = append(r.Errors, *ec)
	}
	sort.Slice(r.Errors, func(i, j int) bool {
		a, b := r.Errors[i], r.Errors[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Err < b.Err
	})
	sort.Slice(slowest, func(i, j int) bool { return slowest[i].Millis > slowest[j].Millis })
	if len(slowest) > slowestShown {
		slowest = slowest[:slowestShown]
	}
	r.Slowest = slowest
	// The log is oldest first; a stable sort of its reverse is newest first,
	// and equal timestamps keep the later log line first, as it was written.
	for i, j := 0, len(r.Last)-1; i < j; i, j = i+1, j-1 {
		r.Last[i], r.Last[j] = r.Last[j], r.Last[i]
	}
	sort.SliceStable(r.Last, func(i, j int) bool { return r.Last[i].When.After(r.Last[j].When) })
	if len(r.Last) > lastN {
		r.Last = r.Last[:lastN]
	}
	for w, n := range whoS {
		r.Who = append(r.Who, WhoCount{Who: whoWord(w), Runs: n})
	}
	sort.Slice(r.Who, func(i, j int) bool {
		a, b := r.Who[i], r.Who[j]
		if a.Runs != b.Runs {
			return a.Runs > b.Runs
		}
		return a.Who < b.Who
	})
	r.Empty = emptySpan(r.Runs, entries, since, only)
	return r
}

// emptySpan explains a span with no runs inside a log that has runs: saying
// "no runs in the usage log" there would hide that --since or --only, not the
// log, is why nothing shows. Empty when the span has runs or the log is empty.
func emptySpan(runs int, entries []Entry, since time.Time, only string) string {
	if runs > 0 || len(entries) == 0 {
		return ""
	}
	why := "in this span"
	switch {
	case only != "" && since.IsZero():
		why = "by " + only
	case only != "":
		why = "by " + only + " in this span"
	}
	return fmt.Sprintf("%d runs in the log, none %s (oldest %s, newest %s)",
		len(entries), why, entries[0].When.UTC().Format(time.RFC3339), entries[len(entries)-1].When.UTC().Format(time.RFC3339))
}

// whoWord names a log's who value as docs/daily-use.md promises: a terminal, a
// service or another program. The log's own values (tty, unit, other) are
// what they were written with, and "unit" said nothing to a reader who had
// no service in the session (#861).
func whoWord(who string) string {
	switch who {
	case "tty":
		return "terminal"
	case "unit":
		return "service"
	case "other":
		return "program"
	}
	// A field is free text: the who value is one word on one line, whatever
	// the log holds (a newline would split a summary row).
	return oneLine(who)
}

// Caller names a caller as a person typed it -- terminal, service or program,
// or the log's own tty, unit or other -- and returns "" for anything else:
// the word `bssh usage --only` accepts.
func Caller(s string) string {
	switch w := whoWord(s); w {
	case "terminal", "service", "program":
		return w
	}
	return ""
}

// shortCmd keeps an example command on one line and short, from its start.
func shortCmd(cmd string) string {
	cmd = oneLine(cmd)
	if len(cmd) <= exampleShown {
		return cmd
	}
	cut := exampleShown
	for cut > 0 && !utf8Start(cmd[cut]) {
		cut--
	}
	return cmd[:cut] + "…"
}

// tailCmd keeps the end of a command in the last list: when it is cut, the
// marker goes first, so what is shown is the script or argument that failed,
// not the network path it ran on.
func tailCmd(cmd string) string {
	cmd = oneLine(cmd)
	if len(cmd) <= exampleShown {
		return cmd
	}
	start := len(cmd) - exampleShown
	for start < len(cmd) && !utf8Start(cmd[start]) {
		start++
	}
	return "…" + cmd[start:]
}

// shortLine keeps an error on one line, cut from its end: it is a sentence,
// and its start names the failure.
func shortLine(s string) string {
	s = oneLine(s)
	if len(s) <= exampleShown {
		return s
	}
	cut := exampleShown
	for cut > 0 && !utf8Start(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

// oneLine joins a text's whitespace runs and drops every other control
// character, so a multi-line error or command stays on the one line a summary
// row is, and an escape sequence (a member's stderr text can carry one) is
// printed as text instead of acting on the reader's terminal.
func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.Join(strings.Fields(s), " "))
}

// Lines is the summary as `bssh usage` prints it: one line for an empty
// span, else the counts, then days, errors, slowest commands and callers.
// LastOnly drops all of that and keeps the last list: `--last N` alone is a
// person asking what they just ran, and the aggregates (over the whole log)
// buried those N rows (#1368). A report with no last list ignores it.
func (r Report) Lines() []string {
	if r.Runs == 0 {
		if r.Empty != "" {
			if r.Since.IsZero() {
				// No --since: --only alone left nothing, and the span's
				// own sentence names the caller.
				return []string{r.Empty}
			}
			return []string{fmt.Sprintf("no runs since %s: %s", r.Since.UTC().Format(time.RFC3339), r.Empty)}
		}
		if !r.Since.IsZero() {
			return []string{fmt.Sprintf("no runs since %s", r.Since.UTC().Format(time.RFC3339))}
		}
		return []string{"no runs in the usage log"}
	}
	head := fmt.Sprintf("%d runs, %d failed", r.Runs, r.Failed)
	if !r.Since.IsZero() {
		head += fmt.Sprintf(" since %s", r.Since.UTC().Format(time.RFC3339))
	}
	lines := []string{head}
	for _, d := range r.Days {
		lines = append(lines, fmt.Sprintf("  %s  %d runs, %d failed", d.Day, d.Runs, d.Failed))
	}
	if len(r.Errors) > 0 {
		// Sorted by count, so the long tail is dropped from the end; the head
		// says how many distinct errors the summary left out.
		shown := r.Errors
		if len(shown) > errorsShown {
			shown = shown[:errorsShown]
		}
		lines = append(lines, "errors:")
		for _, e := range shown {
			lines = append(lines, fmt.Sprintf("  %d× %s  (%s)", e.Count, e.Err, e.Example))
		}
		if rest := len(r.Errors) - len(shown); rest > 0 {
			lines = append(lines, fmt.Sprintf("  … %d more distinct errors", rest))
		}
	}
	// The slowest list is over every run of the span, not the --last list: it
	// is the whole report's, and says how many runs it chose from.
	if len(r.Slowest) > 0 {
		lines = append(lines, fmt.Sprintf("slowest: (of %d runs)", r.Runs))
		for _, s := range r.Slowest {
			lines = append(lines, fmt.Sprintf("  %6d ms  %s  %-8s rc %d  %s", s.Millis, s.When.UTC().Format("2006-01-02T15:04Z"), s.Who, s.RC, s.Cmd))
		}
	}
	if len(r.Who) > 0 {
		parts := make([]string, 0, len(r.Who))
		for _, w := range r.Who {
			parts = append(parts, fmt.Sprintf("%s %d", w.Who, w.Runs))
		}
		lines = append(lines, "who: "+strings.Join(parts, ", "))
	}
	if rows := lastLines(r.Last); len(rows) > 0 {
		if r.LastOnly {
			return rows
		}
		lines = append(lines, rows...)
	}
	return lines
}

// lastLines is the last: section: one row per recent run, newest first.
func lastLines(last []RunRef) []string {
	if len(last) == 0 {
		return nil
	}
	lines := []string{"last:"}
	for _, s := range last {
		line := fmt.Sprintf("  %s  %-8s rc %d  %5d ms  %s", s.When.UTC().Format("2006-01-02T15:04Z"), s.Who, s.RC, s.Millis, s.Cmd)
		// The parentheses hold why a run failed, so only a failed run
		// shows them: a command that succeeds but writes to stderr
		// (#1280: `bssh home 'echo o; echo e >&2'`, rc 0, "(e)") is
		// not a row a person scanning for what broke should pick.
		if s.Err != "" && s.RC != 0 {
			line += "  (" + shortLine(s.Err) + ")"
		}
		lines = append(lines, line)
	}
	return lines
}

// inSpan reports whether e is one of the runs a summary is about: started
// after since (any time when it is zero) and by caller only (any when empty).
func inSpan(e Entry, since time.Time, only string) bool {
	if !since.IsZero() && !e.When.After(since) {
		return false
	}
	return only == "" || whoWord(e.Who) == only
}
