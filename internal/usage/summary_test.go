package usage

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func day(d int) time.Time { return time.Date(2026, 12, d, 12, 0, 0, 0, time.UTC) }

// fixture is a log with runs on two days, one error repeated, and a slow run.
func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, e := range []Entry{
		{When: day(8), Who: "tty", Net: "home", Cmd: "home true", RC: 0, Elapsed: 20 * time.Millisecond},
		{When: day(8), Who: "other", Cmd: "nosuchnet true", RC: 1, Elapsed: 5 * time.Millisecond, Err: "bssh: unknown network nosuchnet"},
		{When: day(9), Who: "unit", Cmd: "home sleep 3", RC: 0, Elapsed: 3000 * time.Millisecond},
		{When: day(9), Who: "other", Cmd: "nosuchnet ls", RC: 1, Elapsed: 6 * time.Millisecond, Err: "bssh: unknown network nosuchnet"},
	} {
		Record(dir, e)
	}
	return Path(dir)
}

// TestSummarizeCounts: days newest first, failures, errors by count with the
// first example, slowest first, and who.
func TestSummarizeCounts(t *testing.T) {
	path := fixture(t)
	entries, bad, err := ReadLog(path)
	if err != nil || bad != 0 || len(entries) != 4 {
		t.Fatalf("ReadLog = %d entries, %d bad, %v; want 4, 0, nil", len(entries), bad, err)
	}
	r := Summarize(entries, time.Time{}, 0, "")
	if r.Runs != 4 || r.Failed != 2 {
		t.Errorf("runs, failed = %d, %d; want 4, 2", r.Runs, r.Failed)
	}
	if len(r.Days) != 2 || r.Days[0].Day != "2026-12-09" || r.Days[0].Runs != 2 || r.Days[0].Failed != 1 {
		t.Errorf("days = %+v, want 2026-12-09 (2 runs, 1 failed) first", r.Days)
	}
	if len(r.Errors) != 1 || r.Errors[0].Count != 2 || r.Errors[0].Example != "nosuchnet true" {
		t.Errorf("errors = %+v, want one error ×2 with example [nosuchnet true]", r.Errors)
	}
	if len(r.Slowest) != 4 || r.Slowest[0].Cmd != "home sleep 3" || r.Slowest[0].Millis != 3000 {
		t.Errorf("slowest = %+v, want home sleep 3 (3000 ms) first", r.Slowest)
	}
	if len(r.Who) != 3 || r.Who[0] != (WhoCount{Who: "program", Runs: 2}) {
		t.Errorf("who = %+v, want program 2 first", r.Who)
	}
}

// TestSummarizeSince: --since keeps only runs started after the cutoff.
func TestSummarizeSince(t *testing.T) {
	entries, _, err := ReadLog(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	r := Summarize(entries, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), 0, "")
	if r.Runs != 2 || r.Failed != 1 {
		t.Errorf("since 2026-12-09: runs, failed = %d, %d; want 2, 1", r.Runs, r.Failed)
	}
	if len(r.Days) != 1 || r.Days[0].Day != "2026-12-09" {
		t.Errorf("days = %+v, want only 2026-12-09", r.Days)
	}
}

// TestSummarizeSinceKeepsLast: --since and --last together list only runs of
// the same span the counts are about, so the two sections of one report never
// disagree about which runs are in it.
func TestSummarizeSinceKeepsLast(t *testing.T) {
	entries, _, err := ReadLog(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	r := Summarize(entries, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), 10, "")
	if len(r.Last) != 2 {
		t.Fatalf("last = %+v, want the 2 runs since 2026-12-09", r.Last)
	}
	for _, run := range r.Last {
		if run.When.Before(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)) {
			t.Errorf("last kept %+v, before the since cutoff", run)
		}
	}
}

// TestEmptySpanSaysTheLogHasRuns: a --since span with no runs inside a log
// that has runs names the log's own range, so "no runs" is not mistaken for an
// empty log: the owner reported exactly that disagreement with --last (#924).
func TestEmptySpanSaysTheLogHasRuns(t *testing.T) {
	entries, _, err := ReadLog(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	lines := Summarize(entries, day(11), 0, "").Lines()
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "no runs since 2026-12-11T12:00:00Z: ") {
		t.Fatalf("Lines() = %q, want one line naming the span", lines)
	}
	if !strings.Contains(lines[0], "4 runs in the log") || !strings.Contains(lines[0], "newest 2026-12-09T12:00:00Z") {
		t.Errorf("line = %q, want the log's count and newest run", lines[0])
	}
}

// TestSummarizeLast: --last keeps the newest N runs with their exit codes,
// newest first whatever order the log holds them in, and prints them last.
func TestSummarizeLast(t *testing.T) {
	entries := []Entry{
		{When: day(8), Cmd: "home true", Elapsed: 20 * time.Millisecond},
		{When: day(9), Cmd: "nosuchnet ls", RC: 1, Elapsed: 6 * time.Millisecond},
		{When: day(10), Cmd: "home sleep 3", Elapsed: 3 * time.Second},
		{When: day(11), Cmd: "nosuchnet true", RC: 1, Elapsed: 5 * time.Millisecond},
	}
	r := Summarize(entries, time.Time{}, 3, "")
	if len(r.Last) != 3 {
		t.Fatalf("last = %+v, want 3 runs", r.Last)
	}
	if r.Last[0].Cmd != "nosuchnet true" || r.Last[0].RC != 1 {
		t.Errorf("last[0] = %+v, want the newest run (nosuchnet true, rc 1)", r.Last[0])
	}
	if r.Last[2].Cmd != "nosuchnet ls" {
		t.Errorf("last[2] = %+v, want the third newest (nosuchnet ls)", r.Last[2])
	}
	lines := r.Lines()
	if lines[len(lines)-4] != "last:" {
		t.Errorf("lines = %q, want a last: section at the end", lines)
	}
	if !strings.Contains(lines[len(lines)-1], "rc 1") || !strings.Contains(lines[len(lines)-1], "nosuchnet ls") {
		t.Errorf("the oldest shown line = %q, want nosuchnet ls with rc 1", lines[len(lines)-1])
	}
	if len(Summarize(entries, time.Time{}, 0, "").Last) != 0 {
		t.Errorf("lastN 0 kept runs, want none")
	}
}

// TestLastRowSaysWho: each last row carries its caller as the who line names
// it, so runs from several callers in one log are told apart (#1094).
func TestLastRowSaysWho(t *testing.T) {
	entries := []Entry{
		{When: day(9), Who: "unit", Cmd: "home true", Elapsed: time.Millisecond},
		{When: day(10), Who: "tty", Cmd: "home ls", Elapsed: time.Millisecond},
	}
	r := Summarize(entries, time.Time{}, 2, "")
	if r.Last[0].Who != "terminal" || r.Last[1].Who != "service" {
		t.Fatalf("last = %+v, want terminal then service", r.Last)
	}
	rows := r.Lines()[len(r.Lines())-2:]
	if !strings.Contains(rows[1], "service") || !strings.Contains(rows[0], "terminal") {
		t.Errorf("rows = %q, want each row's caller", rows)
	}
}

// TestFieldNewlinesStayOnOneRow: a log field is free text -- a member's error
// or a foreign who value can carry a newline -- and every summary row is one
// line: a forged "99 runs" inside a field must not read as a row of its own.
func TestFieldNewlinesStayOnOneRow(t *testing.T) {
	forged := "tty\n  99 runs, 0 failed"
	entries := []Entry{
		{When: day(9), Who: forged, Cmd: "home true", Elapsed: time.Millisecond, Err: "boom\n  errors:\n  99× fake  (fake)"},
	}
	r := Summarize(entries, time.Time{}, 1, "")
	for _, line := range r.Lines() {
		if strings.ContainsAny(line, "\n\r") {
			t.Errorf("row %q holds a newline", line)
		}
	}
	lines := r.Lines()
	want := []string{
		"1 runs, 0 failed",
		"  2026-12-09  1 runs, 0 failed",
		"errors:",
		"  1× boom errors: 99× fake (fake)  (home true)",
		"slowest: (of 1 runs)",
		"       1 ms  2026-12-09T12:00Z  tty 99 runs, 0 failed rc 0  home true",
		"who: tty 99 runs, 0 failed 1",
		"last:",
		"  2026-12-09T12:00Z  tty 99 runs, 0 failed rc 0      1 ms  home true",
	}
	if got := strings.Join(lines, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("Lines() =\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

// TestFieldControlsStayInert: a log field can carry escape sequences (a
// member's stderr text, a foreign who value), and `bssh usage` prints to a
// terminal: an ESC that reached it would clear the screen or set the title,
// so every control character is shown as text, not acted on.
func TestFieldControlsStayInert(t *testing.T) {
	entries := []Entry{
		{When: day(9), Who: "tty\x1b]0;pwned\x07", Cmd: "home true\x1b[2J", Elapsed: time.Millisecond, Err: "bssh: boom\x1b[2J\x00\x7f"},
	}
	r := Summarize(entries, time.Time{}, 1, "")
	for _, line := range r.Lines() {
		for _, c := range line {
			if c < 0x20 || c == 0x7f {
				t.Errorf("row %q holds the control character %q", line, c)
			}
		}
	}
	lines := r.Lines()
	want := []string{
		"1 runs, 0 failed",
		"  2026-12-09  1 runs, 0 failed",
		"errors:",
		"  1× bssh: boom[2J  (home true[2J)",
		"slowest: (of 1 runs)",
		"       1 ms  2026-12-09T12:00Z  tty]0;pwned rc 0  home true[2J",
		"who: tty]0;pwned 1",
		"last:",
		"  2026-12-09T12:00Z  tty]0;pwned rc 0      1 ms  home true[2J",
	}
	if got := strings.Join(lines, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("Lines() =\n%q\nwant\n%q", got, strings.Join(want, "\n"))
	}
}

// TestSummarizeOnly: --only keeps one caller in every section, so the counts,
// who line and last list are all about the runs it kept.
func TestSummarizeOnly(t *testing.T) {
	entries, _, err := ReadLog(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	r := Summarize(entries, time.Time{}, 10, "program")
	if r.Runs != 2 || r.Failed != 2 {
		t.Errorf("only program: runs, failed = %d, %d; want 2, 2", r.Runs, r.Failed)
	}
	if len(r.Who) != 1 || r.Who[0] != (WhoCount{Who: "program", Runs: 2}) {
		t.Errorf("who = %+v, want program 2 alone", r.Who)
	}
	for _, run := range r.Last {
		if run.Who != "program" {
			t.Errorf("last kept %+v, want only program runs", run)
		}
	}
	// The log's own short value names the same caller.
	if got := Summarize(entries, time.Time{}, 0, Caller("other")); got.Runs != 2 {
		t.Errorf("only other: %d runs, want the 2 program runs", got.Runs)
	}
	// A caller with no run says so, naming the filter, not the log.
	empty := Summarize([]Entry{{When: day(9), Who: "tty"}}, time.Time{}, 0, "service").Lines()
	if len(empty) != 1 || !strings.Contains(empty[0], "none by service") {
		t.Errorf("lines = %q, want one line saying no run by service", empty)
	}
	if Caller("nobody") != "" || Caller("program") != "program" || Caller("unit") != "service" {
		t.Errorf("Caller words = %q, %q, %q", Caller("nobody"), Caller("program"), Caller("unit"))
	}
}

// TestLastShowsWhyAndTheCommandsEnd: a failed run's row carries the first
// error the log kept (#883) and a long command keeps its end, where the
// script or argument that failed is, with a marker where it was cut (#884).
func TestLastShowsWhyAndTheCommandsEnd(t *testing.T) {
	long := "/home/me/bssh/tests/corpus/one-machine/alpha.net ./a-very-long-script-name.sh --flag"
	entries := []Entry{
		{When: day(9), Cmd: long, RC: 2, Elapsed: time.Millisecond, Err: "bssh: no member /home/me"},
	}
	r := Summarize(entries, time.Time{}, 1, "")
	if len(r.Last) != 1 || r.Last[0].Err != "bssh: no member /home/me" {
		t.Fatalf("last = %+v, want the run's error kept", r.Last)
	}
	row := r.Lines()[len(r.Lines())-1]
	if !strings.HasPrefix(row, "  ") || !strings.Contains(row, "rc 2") {
		t.Errorf("row = %q, want the rc", row)
	}
	if !strings.Contains(row, "(bssh: no member /home/me)") {
		t.Errorf("row = %q, want the error after the command", row)
	}
	if !strings.Contains(row, "./a-very-long-script-name.sh --flag") {
		t.Errorf("row = %q, want the command's end (the script and its argument) kept", row)
	}
	if !strings.Contains(row, "…") {
		t.Errorf("row = %q, want a … where the command was cut", row)
	}
	if strings.Contains(row, "tests/corpus") {
		t.Errorf("row = %q, want the start cut", row)
	}
}

// TestLastHidesErrorOfASuccessfulRun: a command that succeeds but writes to
// stderr (the owner's `bssh home 'echo o; echo e >&2'`, rc 0) kept "e" in the
// error column, where every failed row says why it failed, so a person
// scanning for what broke yesterday picked it (#1280). Only a run that
// failed shows its error; a successful one shows none.
func TestLastHidesErrorOfASuccessfulRun(t *testing.T) {
	entries := []Entry{
		{When: day(9), Cmd: "home echo o; echo e >&2", RC: 0, Elapsed: time.Millisecond, Err: "e"},
		{When: day(10), Cmd: "home cat /nope", RC: 1, Elapsed: time.Millisecond, Err: "cat: /nope: No such file or directory"},
	}
	r := Summarize(entries, time.Time{}, 2, "")
	rows := r.Lines()[len(r.Lines())-2:]
	if strings.Contains(rows[1], "(e)") {
		t.Errorf("row = %q, want no error text for the rc 0 run", rows[1])
	}
	if !strings.Contains(rows[0], "(cat: /nope: No such file or directory)") {
		t.Errorf("row = %q, want the failed run's error kept", rows[0])
	}
	if r.Last[1].Err != "e" {
		t.Errorf("last[1].Err = %q, want the log's error kept in the report", r.Last[1].Err)
	}
}

// TestLastOnlyKeepsJustTheLastRows: --last alone is "what did I just run", so
// the report keeps only the last: section -- the counts, days, errors, slowest
// and who lines are over the whole log and bury it (#1368). Without LastOnly
// the same report is the whole summary, and an empty last list ignores it.
func TestLastOnlyKeepsJustTheLastRows(t *testing.T) {
	entries := []Entry{
		{When: day(9), Who: "tty", Cmd: "home true", Elapsed: time.Millisecond},
		{When: day(10), Who: "tty", Cmd: "home ls", RC: 1, Elapsed: 2 * time.Millisecond, Err: "bssh: boom"},
	}
	r := Summarize(entries, time.Time{}, 2, "")
	whole := r.Lines()
	if len(whole) < 5 || whole[0] != "2 runs, 1 failed" {
		t.Fatalf("without LastOnly lines = %q, want the whole summary", whole)
	}
	r.LastOnly = true
	got := r.Lines()
	want := []string{
		"last:",
		"  2026-12-10T12:00Z  terminal rc 1      2 ms  home ls  (bssh: boom)",
		"  2026-12-09T12:00Z  terminal rc 0      1 ms  home true",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("LastOnly lines =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	r.Last = nil
	if got := r.Lines(); len(got) < 2 || got[0] != "2 runs, 1 failed" {
		t.Errorf("LastOnly with no last list lines = %q, want the whole summary", got)
	}
}

// TestErrorsCapped: a long tail of distinct errors is summed up in one line,
// so --last N stays readable however many errors the log holds.
func TestErrorsCapped(t *testing.T) {
	var entries []Entry
	for i := range errorsShown + 5 {
		entries = append(entries, Entry{
			When: day(1), Cmd: "home true", RC: 1,
			Err: fmt.Sprintf("bssh: error %02d", i),
		})
	}
	lines := Summarize(entries, time.Time{}, 0, "").Lines()
	shown, last := 0, ""
	for _, line := range lines {
		if strings.Contains(line, "× bssh: error") {
			shown++
		}
		if strings.Contains(line, "more distinct errors") {
			last = line
		}
	}
	if shown != errorsShown {
		t.Errorf("%d errors shown, want %d", shown, errorsShown)
	}
	if !strings.Contains(last, "5 more distinct errors") {
		t.Errorf("tail line = %q, want 5 more distinct errors", last)
	}
}

// TestReadLogDamaged: a cut line and a foreign line are skipped and counted,
// whole records around them still read.
func TestReadLogDamaged(t *testing.T) {
	path := fixture(t)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(whole), "\n")
	damaged := lines[0] + `{"ts":"2026-12-09T12:00:00Z","who":"ot` + "\n" + "not json\n" + strings.Join(lines[1:], "")
	if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, bad, err := ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 || bad != 2 {
		t.Errorf("ReadLog = %d entries, %d bad; want 4 whole, 2 damaged", len(entries), bad)
	}
}

// TestReadLogOverLongLine: a line past maxLine is damage; it is counted and
// skipped, and the whole records after it still read.
func TestReadLogOverLongLine(t *testing.T) {
	path := fixture(t)
	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.SplitAfter(string(whole), "\n")
	junk := strings.Repeat("a", maxLine+4096)
	damaged := lines[0] + junk + "\n" + strings.Join(lines[1:], "")
	if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
		t.Fatal(err)
	}
	entries, bad, err := ReadLog(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 4 || bad != 1 {
		t.Errorf("ReadLog = %d entries, %d bad; want 4 whole, 1 damaged", len(entries), bad)
	}
}

// TestReadLogMissing: a missing log is an empty log, and reads as one line.
func TestReadLogMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.jsonl")
	entries, bad, err := ReadLog(path)
	if err != nil || bad != 0 || len(entries) != 0 {
		t.Fatalf("ReadLog(missing) = %d, %d, %v; want 0, 0, nil", len(entries), bad, err)
	}
	lines := Summarize(entries, time.Time{}, 0, "").Lines()
	if len(lines) != 1 || lines[0] != "no runs in the usage log" {
		t.Errorf("Lines() = %q, want one line saying there are no runs", lines)
	}
}

// TestReportLines: the summary is readable lines, head first.
func TestReportLines(t *testing.T) {
	entries, _, err := ReadLog(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	lines := Summarize(entries, time.Time{}, 0, "").Lines()
	want := []string{
		"4 runs, 2 failed",
		"  2026-12-09  2 runs, 1 failed",
		"  2026-12-08  2 runs, 1 failed",
		"errors:",
		"  2× bssh: unknown network nosuchnet  (nosuchnet true)",
		"slowest: (of 4 runs)",
		"    3000 ms  2026-12-09T12:00Z  service  rc 0  home sleep 3",
		"      20 ms  2026-12-08T12:00Z  terminal rc 0  home true",
		"       6 ms  2026-12-09T12:00Z  program  rc 1  nosuchnet ls",
		"       5 ms  2026-12-08T12:00Z  program  rc 1  nosuchnet true",
		"who: program 2, service 1, terminal 1",
	}
	if got := strings.Join(lines, "\n"); got != strings.Join(want, "\n") {
		t.Errorf("Lines() =\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

// TestSlowestRowSaysWhenWhoAndRC: a slowest row is not just a duration (#1236:
// a 28-hour row read as a hung command when it was a session that sat open).
// It names the run's start, caller and exit code, and its header says how many
// runs it was chosen from -- the whole span, also when --last lists fewer.
func TestSlowestRowSaysWhenWhoAndRC(t *testing.T) {
	entries := []Entry{
		{When: day(8), Who: "tty", Cmd: "home sleep 100", Elapsed: 100 * time.Second, RC: 129},
		{When: day(9), Who: "unit", Cmd: "home true", Elapsed: time.Millisecond},
	}
	lines := Summarize(entries, time.Time{}, 1, "").Lines()
	// The slowest section runs from its header to the who line.
	start := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "slowest:") {
			start = i
			break
		}
	}
	end := start
	for end < len(lines) && !strings.HasPrefix(lines[end], "who:") {
		end++
	}
	slow := lines[start:end]
	if len(slow) != 3 || slow[0] != "slowest: (of 2 runs)" {
		t.Fatalf("slowest section = %q, want a header over 2 runs and 2 rows", slow)
	}
	want := "  100000 ms  2026-12-08T12:00Z  terminal rc 129  home sleep 100"
	if slow[1] != want {
		t.Errorf("slowest row = %q, want %q", slow[1], want)
	}
}
