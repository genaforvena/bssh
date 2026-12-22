package interp

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// History is the shell's history list, shared by everything that reads or
// writes it: the interactive line editor records each accepted line, and the
// history builtin lists, edits and saves them. A subshell gets its own copy,
// so `(history -c)` does not clear the parent's list, as in bash.
type History struct {
	entries []string
	// written is how many entries the history file already has (the -a
	// boundary); read is how many lines of it have been read (the -n one).
	written int
	read    int
}

// NewHistory returns an empty history list.
func NewHistory() *History { return &History{} }

// Len is the number of entries.
func (h *History) Len() int { return len(h.entries) }

// At is the i'th entry, counting from 0, as the line editor walks it.
func (h *History) At(i int) string { return h.entries[i] }

// Add records a line.
func (h *History) Add(line string) { h.entries = append(h.entries, line) }

// clone copies the list and its file positions for a subshell.
func (h *History) clone() *History {
	if h == nil {
		return nil
	}
	return &History{
		entries: append([]string(nil), h.entries...),
		written: h.written,
		read:    h.read,
	}
}

// History sets the shell's history list. The interactive line editor and the
// history builtin must share one; without it a shell has none, and the
// builtin works on an empty list of its own.
func HistoryList(h *History) RunnerOption {
	return func(r *Runner) error {
		r.history = h
		return nil
	}
}

// historyUsage is bash's line for a bad option or a missing argument.
const historyUsage = "history [-c] [-d offset] [n] or history -anrw [filename] or history -ps arg [arg...]"

// historyFile is the file the file options use: the argument, or $HISTFILE.
func (r *Runner) historyFile(arg string) string {
	if arg != "" {
		return arg
	}
	return r.Env.Get("HISTFILE").String()
}

// historyBuiltin implements bash's history builtin over the shell's list: a
// listing (all, or the last n), -c to clear, -d to delete one entry, -a/-n/-r/-w
// to append, read new, read all and write the history file, -p to print
// arguments after history expansion, and -s to record arguments as one entry.
func (r *Runner) historyBuiltin(args []string) exitStatus {
	h := r.history
	if h == nil {
		h = &History{}
	}
	var clear, deleteFlag, appendFlag, readNew, readAll, writeFlag, printFlag, addFlag bool
	offset := 0
	rest := args
	for len(rest) > 0 && strings.HasPrefix(rest[0], "-") && rest[0] != "-" {
		flag := rest[0]
		if flag == "--" {
			rest = rest[1:]
			break
		}
		rest = rest[1:]
		for i := 1; i < len(flag); i++ {
			switch c := flag[i]; c {
			case 'c':
				clear = true
			case 'd':
				deleteFlag = true
				num := flag[i+1:]
				if num == "" {
					if len(rest) == 0 {
						r.errf("history: -d: option requires an argument\n")
						r.errf("history: usage: %s\n", historyUsage)
						return exitStatus{code: 2}
					}
					num, rest = rest[0], rest[1:]
				}
				n, err := strconv.Atoi(num)
				if err != nil {
					// bash words a -d argument it cannot parse as a
					// position, not as a non-number (as a bare n does).
					r.errf("history: %s: history position out of range\n", num)
					return exitStatus{code: 1}
				}
				offset = n
				i = len(flag) // the attached argument took the rest
			case 'a':
				appendFlag = true
			case 'n':
				readNew = true
			case 'r':
				readAll = true
			case 'w':
				writeFlag = true
			case 'p':
				printFlag = true
			case 's':
				addFlag = true
			default:
				r.errf("history: -%c: invalid option\n", c)
				r.errf("history: usage: %s\n", historyUsage)
				return exitStatus{code: 2}
			}
		}
	}

	switch {
	case addFlag:
		// -s records the rest verbatim as one entry, even another flag
		// (`history -s a -p` records "a -p").
		if len(rest) > 0 {
			h.Add(strings.Join(rest, " "))
		}
		return exitStatus{}
	case printFlag:
		for _, arg := range rest {
			line, ok := h.expand(arg)
			if !ok {
				r.errf("history: %s: history expansion failed\n", arg)
				return exitStatus{code: 1}
			}
			r.outf("%s\n", line)
		}
		return exitStatus{}
	case deleteFlag:
		return h.delete(r, offset)
	case clear, appendFlag, readNew, readAll, writeFlag:
		if clear {
			// The list is emptied, but where the history file was
			// left is not forgotten, as in bash: a later -a adds
			// only what came after the last write.
			h.entries = nil
		}
		file := ""
		if len(rest) > 0 {
			file = rest[0]
		}
		file = r.historyFile(file)
		status := exitStatus{}
		if readAll {
			status = h.readFile(file, -1)
		}
		if readNew && status.code == 0 {
			status = h.readFile(file, h.read)
		}
		// -a only creates the file, so a missing file is not an error
		// there; a failed write still is.
		if appendFlag && status.code == 0 {
			status = h.appendFile(file)
		}
		if writeFlag && status.code == 0 {
			status = h.writeFile(file)
		}
		return status
	}
	// A plain listing: all, or the last n entries (a negative n lists from
	// that offset, as bash does).
	if len(rest) > 1 {
		r.errf("history: too many arguments\n")
		return exitStatus{code: 1}
	}
	start := 0
	if len(rest) == 1 {
		n, err := strconv.Atoi(rest[0])
		if err != nil {
			r.errf("history: %s: numeric argument required\n", rest[0])
			return exitStatus{code: 1}
		}
		switch {
		case n < 0:
			start = len(h.entries) + n
			if start < 0 {
				start = 0
			}
		case n < len(h.entries):
			start = len(h.entries) - n
		}
	}
	for i := start; i < len(h.entries); i++ {
		r.outf("%5d  %s\n", i+1, h.entries[i])
	}
	return exitStatus{}
}

// delete removes the entry at a bash history offset: 1-based from the start,
// or negative from the end (-1 is the last). An offset naming no entry (0, or
// past either end) is an error, as in bash.
func (h *History) delete(r *Runner, offset int) exitStatus {
	index := offset
	if offset <= 0 {
		index = len(h.entries) + offset + 1
	}
	if index < 1 || index > len(h.entries) {
		r.errf("history: %d: history position out of range\n", offset)
		return exitStatus{code: 1}
	}
	h.entries = append(h.entries[:index-1], h.entries[index:]...)
	return exitStatus{}
}

// expand is bash's -p: an argument starting with ! is a history reference
// (!! the last entry, !n the n'th), optionally with one :s/old/new/
// substitution; anything else is printed as it is.
func (h *History) expand(arg string) (string, bool) {
	if !strings.HasPrefix(arg, "!") || len(h.entries) == 0 {
		if strings.HasPrefix(arg, "!") {
			return "", false
		}
		return arg, true
	}
	body := arg[1:]
	subst := ""
	if i := strings.Index(body, ":s/"); i >= 0 {
		body, subst = body[:i], body[i+3:]
	}
	var index int
	switch {
	case body == "":
		index = len(h.entries) - 1
	case isDigits(body):
		n, _ := strconv.Atoi(body)
		if n < 1 || n > len(h.entries) {
			return "", false
		}
		index = n - 1
	default:
		return "", false
	}
	line := h.entries[index]
	if subst != "" {
		parts := strings.SplitN(subst, "/", 3)
		if len(parts) < 2 {
			return "", false
		}
		old, new := parts[0], parts[1]
		if !strings.Contains(line, old) {
			return "", false
		}
		line = strings.Replace(line, old, new, 1)
	}
	return line, true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// readFile appends the lines of the history file from line `from` on (all when
// from is negative). A missing or unreadable file (or no name) is a silent
// no-op with status 1, as in bash.
func (h *History) readFile(file string, from int) exitStatus {
	if file == "" {
		return exitStatus{}
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return exitStatus{code: 1}
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(data) == 0 {
		lines = nil
	}
	if from < 0 {
		from = 0
	}
	for _, line := range lines[min(from, len(lines)):] {
		h.entries = append(h.entries, line)
	}
	h.read = len(lines)
	return exitStatus{}
}

// appendFile adds the entries written since the last write to the history
// file.
func (h *History) appendFile(file string) exitStatus {
	if file == "" {
		return exitStatus{}
	}
	if h.written > len(h.entries) {
		h.written = len(h.entries)
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return exitStatus{code: 1}
	}
	defer f.Close()
	for _, line := range h.entries[h.written:] {
		if _, err := fmt.Fprintln(f, line); err != nil {
			return exitStatus{code: 1}
		}
	}
	h.written = len(h.entries)
	return exitStatus{}
}

// writeFile replaces the history file with the whole list.
func (h *History) writeFile(file string) exitStatus {
	if file == "" {
		return exitStatus{}
	}
	var b strings.Builder
	for _, line := range h.entries {
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if err := os.WriteFile(file, []byte(b.String()), 0o600); err != nil {
		return exitStatus{code: 1}
	}
	h.written = len(h.entries)
	return exitStatus{}
}
