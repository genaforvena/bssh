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
	// lastMatch is the word the last !?string? search matched, for the %
	// designator; lastSubst is the last :s/old/new/, for :&.
	lastMatch string
	lastOld   string
	lastNew   string
}

// NewHistory returns an empty history list.
func NewHistory() *History { return &History{} }

// Len is the number of entries.
func (h *History) Len() int { return len(h.entries) }

// At is the i'th entry, counting from 0, as the line editor walks it.
func (h *History) At(i int) string { return h.entries[i] }

// Add records a line.
func (h *History) Add(line string) { h.entries = append(h.entries, line) }

func (h *History) clone() *History {
	if h == nil {
		return nil
	}
	c := *h
	c.entries = append([]string(nil), h.entries...)
	return &c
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

// expand is bash's -p: it expands every history reference in the argument,
// as an interactive line would: an event (!n, !-n, !!, !prefix, !?string?),
// then a word designator (0 n ^ $ * % n-m n- -m n- - n*) and a chain of
// modifiers (h t r e q x p s/old/new/ &, with g before s or &). A ! inside
// single quotes, escaped by a backslash, or followed by a space, tab,
// newline or = is literal. Anything that does not name history fails,
// which the caller reports for the whole argument.
func (h *History) expand(arg string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(arg); {
		switch c := arg[i]; c {
		case '\\':
			if i+1 < len(arg) {
				b.WriteString(arg[i : i+2])
				i += 2
			} else {
				b.WriteByte(c)
				i++
			}
		case '\'':
			j := strings.IndexByte(arg[i+1:], '\'')
			if j < 0 {
				b.WriteString(arg[i:])
				i = len(arg)
			} else {
				b.WriteString(arg[i : i+j+2])
				i += j + 2
			}
		case '!':
			if i+1 >= len(arg) || strings.ContainsRune(" \t\n\r=", rune(arg[i+1])) {
				b.WriteByte(c)
				i++
				continue
			}
			text, next, ok := h.expandAt(arg, i, b.String())
			if !ok {
				return "", false
			}
			b.WriteString(text)
			i = next
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String(), true
}

// expandAt expands the history reference at arg[i] (a '!') and returns the
// text and the index after it. sofar is the line before it, for !#.
func (h *History) expandAt(arg string, i int, sofar string) (string, int, bool) {
	j := i + 1
	var entry string
	// The event: a number, -n, !!, a prefix, ?substring?, or #.
	switch {
	case j < len(arg) && arg[j] == '!':
		if len(h.entries) == 0 {
			return "", 0, false
		}
		entry = h.entries[len(h.entries)-1]
		j++
	case j < len(arg) && arg[j] == '#':
		entry = sofar
		j++
	case j < len(arg) && arg[j] == '?':
		k := strings.IndexByte(arg[j+1:], '?')
		var sub string
		if k < 0 {
			sub, j = arg[j+1:], len(arg)
		} else {
			sub, j = arg[j+1:j+1+k], j+k+2
		}
		idx := -1
		for n := len(h.entries) - 1; n >= 0; n-- {
			if strings.Contains(h.entries[n], sub) {
				idx = n
				break
			}
		}
		if idx < 0 {
			return "", 0, false
		}
		entry = h.entries[idx]
		h.lastMatch = lastWordOf(entry, sub)
	case j < len(arg) && arg[j] == '-' && j+1 < len(arg) && isDigit(arg[j+1]):
		j++
		n := 0
		for j < len(arg) && isDigit(arg[j]) {
			n = n*10 + int(arg[j]-'0')
			j++
		}
		if n < 1 || n > len(h.entries) {
			return "", 0, false
		}
		entry = h.entries[len(h.entries)-n]
	case j < len(arg) && isDigit(arg[j]):
		n := 0
		for j < len(arg) && isDigit(arg[j]) {
			n = n*10 + int(arg[j]-'0')
			j++
		}
		if n < 1 || n > len(h.entries) {
			return "", 0, false
		}
		entry = h.entries[n-1]
	default:
		start := j
		for j < len(arg) && !strings.ContainsRune(":^$*%- \t\n", rune(arg[j])) {
			j++
		}
		prefix := arg[start:j]
		idx := -1
		for n := len(h.entries) - 1; n >= 0; n-- {
			if strings.HasPrefix(h.entries[n], prefix) {
				idx = n
				break
			}
		}
		if idx < 0 {
			return "", 0, false
		}
		entry = h.entries[idx]
	}

	words := historyWords(entry)
	L := len(words)
	var sel []string
	hasSel := false
	pick := func(a, b int) bool {
		if a < 0 || b >= L || a > b {
			return false
		}
		sel, hasSel = words[a:b+1], true
		return true
	}
	pickOpen := func(a int) bool { // n- : up to the word before the last
		if a < 0 || a >= L {
			return false
		}
		sel, hasSel = words[a:L-1], true
		return true
	}
	pickSingle := func(n int) bool {
		if n < 0 || n >= L {
			return false
		}
		sel, hasSel = words[n:n+1], true
		return true
	}
	pickShort := func(c byte) bool {
		switch c {
		case '^':
			return pickSingle(1)
		case '$':
			return pickSingle(L - 1)
		case '*':
			return pick(1, L-1)
		case '%':
			for k := len(words) - 1; k >= 0; k-- {
				if words[k] == h.lastMatch {
					return pickSingle(k)
				}
			}
			sel, hasSel = nil, true
			return true
		}
		return false
	}
	if j < len(arg) {
		switch c := arg[j]; {
		case strings.ContainsRune("^$*%", rune(c)):
			if !pickShort(c) {
				return "", 0, false
			}
			j++
			// Only after ^ does a bare * extend to a range (!^*); elsewhere
			// (!$*, !%*) it is literal text.
			if c == '^' && j < len(arg) && arg[j] == '*' {
				if !pick(1, L-1) {
					return "", 0, false
				}
				j++
			}
		case c == '-':
			j++
			if j < len(arg) && isDigit(arg[j]) {
				n := 0
				for j < len(arg) && isDigit(arg[j]) {
					n = n*10 + int(arg[j]-'0')
					j++
				}
				if !pick(0, n) {
					return "", 0, false
				}
			} else if !pickOpen(0) {
				return "", 0, false
			}
		}
	}
	for j < len(arg) && arg[j] == ':' {
		j++
		if j >= len(arg) {
			return "", 0, false
		}
		c := arg[j]
		// A word designator may come after the colon, once.
		if !hasSel && (isDigit(c) || strings.ContainsRune("^$*%-", rune(c))) {
			switch {
			case isDigit(c):
				a := 0
				for j < len(arg) && isDigit(arg[j]) {
					a = a*10 + int(arg[j]-'0')
					j++
				}
				switch {
				case j < len(arg) && arg[j] == '-':
					j++
					if j < len(arg) && isDigit(arg[j]) {
						b := 0
						for j < len(arg) && isDigit(arg[j]) {
							b = b*10 + int(arg[j]-'0')
							j++
						}
						if !pick(a, b) {
							return "", 0, false
						}
					} else if !pickOpen(a) {
						return "", 0, false
					}
				case j < len(arg) && arg[j] == '*':
					j++
					if !pick(a, L-1) {
						return "", 0, false
					}
				default:
					if !pickSingle(a) {
						return "", 0, false
					}
				}
			case c == '-':
				j++
				if j < len(arg) && isDigit(arg[j]) {
					b := 0
					for j < len(arg) && isDigit(arg[j]) {
						b = b*10 + int(arg[j]-'0')
						j++
					}
					if !pick(0, b) {
						return "", 0, false
					}
				} else if !pickOpen(0) {
					return "", 0, false
				}
			default:
				if !pickShort(c) {
					return "", 0, false
				}
				j++
			}
			continue
		}
		// A modifier.
		global := false
		if c == 'g' {
			if j+1 >= len(arg) || (arg[j+1] != 's' && arg[j+1] != '&') {
				return "", 0, false
			}
			global = true
			j++
			c = arg[j]
		}
		line := entry
		if hasSel {
			line = strings.Join(sel, " ")
		}
		switch {
		case c == 's' || c == '&':
			var old, new string
			if c == '&' {
				if h.lastOld == "" {
					return "", 0, false
				}
				old, new = h.lastOld, h.lastNew
				j++
			} else {
				j++
				if j >= len(arg) {
					return "", 0, false
				}
				delim := arg[j]
				j++
				k := strings.IndexByte(arg[j:], delim)
				if k < 0 {
					return "", 0, false
				}
				old = arg[j : j+k]
				j += k + 1
				if k := strings.IndexByte(arg[j:], delim); k >= 0 {
					new = arg[j : j+k]
					j += k + 1
				} else {
					new = arg[j:]
					j = len(arg)
				}
				h.lastOld, h.lastNew = old, new
			}
			if old == "" || !strings.Contains(line, old) {
				return "", 0, false
			}
			if global {
				line = strings.ReplaceAll(line, old, new)
			} else {
				line = strings.Replace(line, old, new, 1)
			}
		case strings.ContainsRune("htreqxp", rune(c)):
			j++
			switch c {
			case 'h':
				if k := strings.LastIndexByte(line, '/'); k >= 0 {
					line = line[:k]
				}
			case 't':
				if k := strings.LastIndexByte(line, '/'); k >= 0 {
					line = line[k+1:]
				}
			case 'r':
				if k := strings.LastIndexByte(line, '.'); k >= 0 {
					line = line[:k]
				}
			case 'e':
				if k := strings.LastIndexByte(line, '.'); k >= 0 {
					line = line[k:]
				}
			case 'q':
				line = shellQuote(line)
			case 'x':
				// bash splits on whitespace only here, quotes or not.
				ws := strings.Fields(line)
				for k, w := range ws {
					ws[k] = shellQuote(w)
				}
				line = strings.Join(ws, " ")
			}
		default:
			return "", 0, false
		}
		// The result of a modifier becomes the selection for the next one.
		sel, hasSel = []string{line}, true
	}
	if hasSel {
		return strings.Join(sel, " "), j, true
	}
	return entry, j, true
}

// historyWords splits an entry into words as history designators count
// them: at whitespace, but not inside quotes or after a backslash. The
// quotes and backslashes stay in the words.
func historyWords(s string) []string {
	var words []string
	start := -1
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\\':
			i++
		case c == '\'' || c == '"':
			quote = c
		case c == ' ' || c == '\t' || c == '\n':
			if start >= 0 {
				words = append(words, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		words = append(words, s[start:])
	}
	return words
}

// wordAt is the word of s holding the byte at pos.
func wordAt(s string, pos int) string {
	if pos < 0 {
		return ""
	}
	start := strings.LastIndexAny(s[:pos], " \t\n") + 1
	end := len(s)
	if k := strings.IndexAny(s[pos:], " \t\n"); k >= 0 {
		end = pos + k
	}
	return s[start:end]
}

// lastWordOf is the word holding the last occurrence of sub, for %.
func lastWordOf(s, sub string) string {
	if k := strings.LastIndex(s, sub); k >= 0 {
		return wordAt(s, k)
	}
	return ""
}

// shellQuote quotes s as one shell word, bash's :q.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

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
