package session

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"mvdan.cc/sh/v3/interp"
)

// lineEditor reads one command line at a time from an interactive terminal,
// with the editing a person expects of a shell: left/right and home/end move
// the cursor, backspace and delete edit around it, Ctrl-U and Ctrl-K kill to
// either end, Ctrl-W kills a word, Up/Down walk the history, Tab completes and
// Ctrl-C discards the line. Ctrl-D on an empty line ends the shell.
//
// It is a line editor, not a full readline: no incremental search, no
// multi-line editing inside one command line beyond what the parser's
// "> " continuation prompt provides.
type lineEditor struct {
	in  *bufio.Reader
	out io.Writer
	// history is the shell's history list, shared with the history
	// builtin so `history` in the shell shows what Up/Down walked.
	history *interp.History
	// complete returns the line with any unique completion applied, and the
	// candidates to print when there are several.
	complete func(line string, pos int) (string, []string)
	// prompt is printed before each line, in reading and redrawing alike.
	prompt func() string
	// live is set when out is the user's terminal: then keys are echoed and
	// the line is redrawn as it is edited. Otherwise the input is already a
	// whole script (a pipe, a file) and lines are returned unchanged.
	live bool
}

func newLineEditor(r io.Reader, w io.Writer) *lineEditor {
	return &lineEditor{in: bufio.NewReader(r), out: w, history: interp.NewHistory()}
}

// state is the line being edited and where the cursor is in it.
type state struct {
	buf     []rune
	pos     int
	histPos int    // index into history; len(history) is the line being typed
	saved   string // the line being typed, kept while walking history
}

// read returns the next line to run, whether it should run, and whether the
// shell should end. Editing keys are applied here; everything else is text.
func (e *lineEditor) read() (line string, run, quit bool) {
	if !e.live {
		return e.readPlain()
	}
	e.drawPrompt()
	st := state{histPos: e.history.Len()}
	for {
		r, _, err := e.in.ReadRune()
		if err != nil {
			// EOF: a last line without a newline still runs, as in sh.
			if len(st.buf) > 0 {
				return string(st.buf), true, false
			}
			fmt.Fprintln(e.out)
			return "", false, true
		}
		switch r {
		case '\r', '\n':
			fmt.Fprint(e.out, "\r\n")
			line = string(st.buf)
			if strings.TrimSpace(line) == "" {
				st = state{histPos: e.history.Len()}
				e.drawPrompt()
				continue
			}
			e.addHistory(line)
			return line, true, false
		case 0x03: // Ctrl-C: discard the line, keep the shell.
			fmt.Fprint(e.out, "^C\r\n")
			e.drawPrompt()
			st = state{histPos: e.history.Len()}
		case 0x04: // Ctrl-D: end of input on an empty line, else delete.
			if len(st.buf) == 0 {
				fmt.Fprint(e.out, "\r\n")
				return "", false, true
			}
			st.delete()
			e.redraw(st)
		case 0x1b: // Escape sequences: arrows, home, end, delete.
			if key, ok := e.escape(); ok {
				e.arrow(key, &st)
			}
		default:
			st.key(e, r)
		}
	}
}

// key applies one rune to the line: a control key edits, anything else is
// inserted at the cursor.
func (st *state) key(e *lineEditor, r rune) {
	switch r {
	case 0x15: // Ctrl-U: kill to the start.
		st.buf = append([]rune{}, st.buf[st.pos:]...)
		st.pos = 0
	case 0x0b: // Ctrl-K: kill to the end.
		st.buf = st.buf[:st.pos]
	case 0x17: // Ctrl-W: kill the word before the cursor.
		start := st.pos
		for start > 0 && st.buf[start-1] == ' ' {
			start--
		}
		for start > 0 && st.buf[start-1] != ' ' {
			start--
		}
		st.buf = append(st.buf[:start], st.buf[st.pos:]...)
		st.pos = start
	case 0x01: // Ctrl-A: start of line.
		st.pos = 0
	case 0x05: // Ctrl-E: end of line.
		st.pos = len(st.buf)
	case 0x7f, 0x08: // Backspace.
		if st.pos > 0 {
			st.buf = append(st.buf[:st.pos-1], st.buf[st.pos:]...)
			st.pos--
		}
	case '\t':
		e.completeLine(st)
	default:
		if r < 0x20 {
			return // an unhandled control key changes nothing
		}
		st.buf = append(st.buf[:st.pos], append([]rune{r}, st.buf[st.pos:]...)...)
		st.pos++
		if st.pos != len(st.buf) {
			e.redraw(*st)
			return
		}
		fmt.Fprint(e.out, string(r))
		return
	}
	e.redraw(*st)
}

// delete removes the rune under the cursor.
func (st *state) delete() {
	if st.pos < len(st.buf) {
		st.buf = append(st.buf[:st.pos], st.buf[st.pos+1:]...)
	}
}

// arrow applies an escape sequence: Up/Down walk the history, Left/Right,
// Home/End and Delete move or edit.
func (e *lineEditor) arrow(key string, st *state) {
	switch key {
	case "[A": // Up
		if st.histPos > 0 {
			if st.histPos == e.history.Len() {
				st.saved = string(st.buf)
			}
			st.histPos--
			st.buf = []rune(e.history.At(st.histPos))
			st.pos = len(st.buf)
		}
	case "[B": // Down
		if st.histPos < e.history.Len() {
			st.histPos++
			if st.histPos == e.history.Len() {
				st.buf = []rune(st.saved)
			} else {
				st.buf = []rune(e.history.At(st.histPos))
			}
			st.pos = len(st.buf)
		}
	case "[C": // Right
		if st.pos < len(st.buf) {
			st.pos++
		}
	case "[D": // Left
		if st.pos > 0 {
			st.pos--
		}
	case "[H", "[1~", "OH": // Home
		st.pos = 0
	case "[F", "[4~", "OF": // End
		st.pos = len(st.buf)
	case "[3~": // Delete
		st.delete()
	}
	e.redraw(*st)
}

// completeLine completes the word before the cursor: it inserts a unique
// completion, or lists the candidates when several match.
func (e *lineEditor) completeLine(st *state) {
	if e.complete == nil {
		return
	}
	line := string(st.buf)
	pos := runeLen(line[:byteLen(line, st.pos)])
	done, cands := e.complete(line, pos)
	if done != line {
		st.buf = []rune(done)
		st.pos = utf8.RuneCountInString(done)
		return
	}
	if len(cands) > 1 {
		fmt.Fprint(e.out, "\r\n"+strings.Join(cands, "  ")+"\r\n")
		e.drawPrompt()
	}
}

// drawPrompt prints the prompt at the start of a line.
func (e *lineEditor) drawPrompt() {
	if e.prompt != nil {
		fmt.Fprint(e.out, e.prompt())
	}
}

// escape reads the rest of an escape sequence and returns it without the
// leading ESC ("[A", "[3~", "OH"), or ok=false for a lone Escape.
func (e *lineEditor) escape() (string, bool) {
	var b strings.Builder
	for {
		r, _, err := e.in.ReadRune()
		if err != nil {
			return "", false
		}
		b.WriteRune(r)
		// A CSI sequence ends in a letter or ~; an SS3 sequence ("OH") is a
		// single letter after "O".
		s := b.String()
		last := s[len(s)-1]
		if s[0] == '[' {
			if (last >= 'A' && last <= 'Z') || (last >= 'a' && last <= 'z') || last == '~' {
				return s, true
			}
			continue
		}
		if s[0] == 'O' && len(s) == 2 {
			return s, true
		}
		return "", false
	}
}

// redraw rewrites the line with the cursor where it is, for a terminal that
// understands carriage return and erase-to-end-of-line.
func (e *lineEditor) redraw(st state) {
	fmt.Fprint(e.out, "\r")
	if e.prompt != nil {
		fmt.Fprint(e.out, e.prompt())
	}
	fmt.Fprint(e.out, string(st.buf), "\x1b[K")
	if back := len(st.buf) - st.pos; back > 0 {
		fmt.Fprintf(e.out, "\x1b[%dD", back)
	}
}

// addHistory records a line, skipping an immediate repeat.
func (e *lineEditor) addHistory(line string) {
	if n := e.history.Len(); n > 0 && e.history.At(n-1) == line {
		return
	}
	e.history.Add(line)
}

// completePath completes the last word of line as a path, relative to dir:
// the longest common prefix of the matching names in its directory, or the
// candidates when several match.
func completePath(line string, pos int, dir string) (string, []string) {
	head, word := splitWord(line[:pos])
	slash := strings.LastIndex(word, "/")
	parent, prefix := dir, word
	if slash >= 0 {
		parent = word[:slash+1]
		prefix = word[slash+1:]
		if !strings.HasPrefix(parent, "/") {
			parent = dir + "/" + parent
		}
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		return line, nil
	}
	var names []string
	for _, ent := range entries {
		name := ent.Name()
		if strings.HasPrefix(name, prefix) {
			if ent.IsDir() {
				name += "/"
			}
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return line, nil
	}
	sort.Strings(names)
	common := names[0]
	for _, n := range names[1:] {
		common = commonPrefix(common, n)
	}
	// Insert the part of the completion past what was already typed.
	insert := common[len(prefix):]
	if len(names) > 1 {
		return line, names
	}
	done := head + word + insert
	return done + line[pos:], nil
}

// splitWord separates the text before the word being completed.
func splitWord(s string) (head, word string) {
	i := strings.LastIndexAny(s, " \t;&|()<>")
	return s[:i+1], s[i+1:]
}

func commonPrefix(a, b string) string {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return a[:n]
}

func runeLen(s string) int { return utf8.RuneCountInString(s) }
func byteLen(s string, r int) int {
	if r <= 0 {
		return 0
	}
	n := 0
	for i := range s {
		if n == r {
			return i
		}
		n++
	}
	return len(s)
}

// readPlain reads a line from non-terminal input: no editing, no echo. It is
// what a script or a pipe expects, and the parser still gets the line whole.
func (e *lineEditor) readPlain() (line string, run, quit bool) {
	text, err := e.in.ReadString('\n')
	if err != nil && text == "" {
		return "", false, true
	}
	line = strings.TrimSuffix(text, "\n")
	return line, true, false
}
