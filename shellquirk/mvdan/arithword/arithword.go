// Package arithword words an arithmetic parse error as dash words it.
//
// dash parses an arithmetic expression with a yacc grammar, so its message
// names the token it wanted at that point: a value it has just read makes it
// expect an operator ("expecting EOF"), a token that can start no primary
// makes it expect one ("expecting primary"), and inside parentheses it
// expects "')'" where it would expect EOF outside. The bssh parser reports
// in its own terms; ParseWord maps that report to dash's word, from the
// parser's message, the expression text and the offset in it.
//
// The same mapping words a syntax error inside a literal $(( )) expansion
// (internal/session) and one in an expression held in a variable, parsed at
// run time by the expander (shellquirk/mvdan/expand), so both paths say what
// dash says.
package arithword

import "strings"

// MissingEnd is what dash says when an arithmetic expansion or a
// parenthesis in it is not closed.
const MissingEnd = "Missing '))'"

// ParseWord words one arithmetic parse error as dash does, from
// the parser's own message. dash's parser is a yacc grammar, so its word
// names the token it wanted at that point: a value it has just read makes
// it expect an operator ("expecting EOF"), a token that can start no
// primary makes it expect one ("expecting primary"), and inside
// parentheses it expects "')'" where it would expect EOF outside.
func ParseWord(msg, expr string, off int, closed bool) (string, bool) {
	parens := parenDepth(expr, off)
	switch {
	case !closed:
		// sh reads the whole expression first: nothing closed it.
		return MissingEnd, true
	case strings.Contains(msg, "reached `)` without matching `[` with `]`"):
		// A `)` closing a bracket that was never closed (`$(( (a[1) ))`):
		// dash has read the subscript as a value and, inside a
		// parenthesis, wants its own `)`.
		if parens > 0 {
			return "expecting ')'", true
		}
		return "expecting EOF", true
	case strings.Contains(msg, "reached `)` without matching"):
		// A `)` the parser did not expect: dash had read a value there
		// and wanted an operator.
		return "expecting EOF", true
	case strings.Contains(msg, "reached LitWord without matching"), strings.Contains(msg, "reached `#` without matching"),
		strings.Contains(msg, "without matching `(` with `)`"):
		return arithmJunkWord(expr, off, parens), true
	case strings.Contains(msg, "end of file unexpected"):
		// A `(` still open at the end (`$(( (1 ))`, `$(( 1 , (2 ))`): dash
		// wants the `)` that closes it, at the level a comma or subscript
		// left est() at, which may be above it (`$(( 1 , (2 ))` is EOF).
		if depth, ok := valueDepth(expr, off); ok {
			if depth > 0 {
				return "expecting ')'", true
			}
			return "expecting EOF", true
		}
		return "expecting ')'", true
	case strings.Contains(msg, "unexpected `"):
		// Junk after a value (`$(( 1 2 ))`, `$(( 1.5 ))`, `$(( 1 ) 2 ))`):
		// dash had read a value and wants the next operator, or the `)`
		// of the parenthesis it is in -- a `(` opened after the value is
		// junk too, not a parenthesis (`x="1 (2"` is EOF). A token that
		// starts no primary (`@`, `.`) is the same when a value came
		// before it, while with no value yet (`x="@ 1"`) dash wants a
		// primary instead. Measured with dash 0.5.12: `x="1 2"` is EOF,
		// `x="(1.5)"` is `)`, `x="@ 1"` is primary.
		if WantsOperand(expr[:off]) {
			return "expecting primary", true
		}
		fallback := "expecting EOF"
		if parens > 0 {
			fallback = "expecting ')'"
		}
		return valueLevelWord(expr, off, fallback), true
	case strings.Contains(msg, "math function calls"), strings.Contains(msg, "floating point arithmetic"):
		// `f(1)`, `1.5`: dash reads `f` or `1` as a value and then cannot
		// read `(` or `.` as an operator, so it wants one -- or the `)` of
		// the parenthesis it is in (`$(( (f(1)) ))` is `)`). Measured with
		// dash 0.5.12: `x="f(1)"` is EOF, `x="(f(1))"` is `)`,
		// `x="1 + f(2)"` is EOF, `x="(1.5)"` is `)`.
		fallback := "expecting EOF"
		if parens > 0 {
			fallback = "expecting ')'"
		}
		return valueLevelWord(expr, off, fallback), true
	case strings.Contains(msg, "not a valid arithmetic operator"):
		// A token that is no operator where dash had a value: it wants the
		// next operator, or the `)` at the level a comma or subscript left
		// (`$(( (1 , 2) @ ))` is `)` even though the `(` is closed).
		fallback := "expecting EOF"
		if parens > 0 {
			fallback = "expecting ')'"
		}
		// With no value read yet (`$(( @ 2 ))`, `$(( 1 + @ 2 ))`) dash's est()
		// has just taken the `@` as the start of a primary and wants the rest
		// of one, not an operator.
		if WantsOperand(expr[:off]) {
			return "expecting primary", true
		}
		return valueLevelWord(expr, off, fallback), true
	case strings.Contains(msg, "ternary operator missing `?` before"):
		// A `:` with no `?` for it. A comma or subscript read a value:
		// dash's est() is at that level and it wants an operator or the
		// `)` there, whatever parenthesis was opened since
		// (`$(( 1 , ( : ) ))` is EOF, `$(( (1 , : ) ))` is `)`).
		if depth, ok := valueDepth(expr, off); ok {
			if inArmValue(expr, off, depth) {
				// A comma or subscript inside a `?` arm leaves est() at
				// the arm's level: it still wants the `:`
				// (`$(( 1 ? 2 , 3 ++ : 4 ))`), while one before the `?`
				// leaves it at that value's level
				// (`$(( 1 , 2 ? 3 ++ : 4 ))` is EOF).
				return "expecting ':'", true
			}
			if depth > 0 {
				return "expecting ')'", true
			}
			return "expecting EOF", true
		}
		if strings.TrimSpace(expr[:off]) == "" || afterBareParen(expr, off) {
			return "expecting primary", true
		}
		if wantsPrimaryWord(expr[:off]) {
			// An operator before the `:` has no operand yet: dash wants a
			// primary (`$(( 1 + : 4 ))`, `$(( 1 ? 2 ++ : 4 ))`).
			return "expecting primary", true
		}
		if parens > 0 {
			return "expecting ')'", true
		}
		return "expecting EOF", true
	case strings.Contains(msg, "ternary operator missing `:` after"):
		// `1 ? 2` with no `:`: dash wants the `:`, in parentheses too,
		// unless a comma or subscript read a value before the `?`: its
		// est() is then at that level and wants an operator or the `)`
		// (`$(( x[1] ? 2 ))` is EOF, `$(( (x[1] ? 2)) ))` is `)`). A
		// subscript inside the arm is read at the arm's level, so the
		// `:` is still what dash wants (`$(( 1 ? x[1] : 4 ))`).
		if depth, ok := valueDepth(expr, off); ok {
			if inArmValue(expr, off, depth) {
				return "expecting ':'", true
			}
			if depth > 0 {
				return "expecting ')'", true
			}
			return "expecting EOF", true
		}
		return "expecting ':'", true
	case strings.Contains(msg, "must be followed by an expression"), strings.Contains(msg, "must follow an expression"):
		return arithmWantedAfterMissingValue(msg, expr, off), true
	case strings.Contains(msg, "must follow a name"):
		if strings.Contains(msg, "`[`") {
			// A `[` with no name before it: dash wants a primary unless a
			// comma or subscript already read a value, and then it is
			// where that value left est().
			return wantedAfterValue(expr, off), true
		}
		return arithmWantedAfterName(msg, expr, off, parens), true
	case strings.Contains(msg, "must be followed by a literal"):
		// `++` or `--` with no name after it: dash wants a primary, unless
		// a comma or subscript already read a value (`$(( 1 , ++ ))`).
		return wantedAfterValue(expr, off), true
	}
	return "", false
}

// wantsPrimaryWord reports whether the token just before a stray `:` leaves
// dash's est() waiting for a primary: an operator with no operand after it
// (`$(( 1 + : 4 ))`, `$(( 1 ? 2 ++ : 4 ))`, `$(( ! : 4 ))`). `!`, `~` and an
// assignment are no operator after a value: dash is done with the expression
// there (`$(( 1 = : 4 ))` and `$(( 1 ! : 4 ))` are EOF), while `@` starts no
// primary and leaves est() where it was.
func wantsPrimaryWord(prefix string) bool {
	if !WantsOperand(prefix) {
		return false
	}
	t := strings.TrimRight(prefix, " \t\n")
	if t == "" {
		return false
	}
	if c := t[len(t)-1]; c == '!' || c == '~' || c == '@' {
		return WantsOperand(t[:len(t)-1])
	}
	if strings.HasSuffix(t, "=") && !strings.HasSuffix(t, "==") &&
		!strings.HasSuffix(t, "!=") && !strings.HasSuffix(t, "<=") && !strings.HasSuffix(t, ">=") {
		return false
	}
	return true
}

// armLevel is the parenthesis depth of the `?` whose true arm off is in, and
// whether there is one: a stray `:` or a value there is at the arm's own
// level (`$(( 1 ? 2 , 3 ++ : 4 ))`), not one of a deeper parenthesis
// (`$(( 1 ? (2 , 3 : 4))` is `)`).
func armLevel(expr string, off int) (depth int, inArm bool) {
	seen := expr[:min(off, len(expr))]
	var open []int // depths of the `?` still waiting for their `:`
	d := 0
	for _, r := range seen {
		switch r {
		case '(':
			d++
		case ')':
			if d > 0 {
				d--
			}
		case '?':
			open = append(open, d)
		case ':':
			if n := len(open); n > 0 && open[n-1] == d {
				open = open[:n-1]
			}
		}
	}
	if len(open) == 0 {
		return 0, false
	}
	return open[len(open)-1], true
}

// inArmValue reports whether the value a comma or subscript read at
// parenthesis depth, in the `?` arm off is in, is at that arm's own level: a
// value read before the `?` leaves est() at its level, not the arm's
// (`$(( 1 , 2 ? 3 ++ : 4 ))` is EOF).
func inArmValue(expr string, off, depth int) bool {
	qd, inArm := armLevel(expr, off)
	if !inArm || qd != depth {
		return false
	}
	q := qpos(expr, off)
	vd, at := valueDepthWithin(expr, q), valueAt(expr, q)
	return vd < 0 || vd != qd || at < 0
}

// arithmWantedAfterMissingValue words a parser error about a missing value.
// A `[` with no name before it starts no subscript, so dash wants a primary
// (`$(( 1 + [ ))`); a comma still leaves it waiting for its `)` inside a
// parenthesis (`$(( (1 ,) ))`); anything else wants the primary first
// (`$(( (1 +) ))`). A comma or subscript already read as a value keeps
// dash where that value left it (`$(( 1 , ))` is EOF, `$(( (1 , @) ))` is
// `)`) even when the failing token opens a parenthesis.
func arithmWantedAfterMissingValue(msg, expr string, off int) string {
	if strings.Contains(msg, "`[`") {
		return wantedAfterValue(expr, off)
	}
	if depth, ok := valueDepth(expr, off); ok {
		if inArmValue(expr, off, depth) {
			// A comma or subscript in the arm leaves est() at the arm's
			// level: it still wants the `:` (`$(( 1 ? 2 , 3 ++ ))`).
			return "expecting ':'"
		}
		if depth > 0 {
			return "expecting ')'"
		}
		return "expecting EOF"
	}
	return arithmWantedAfterOperator(msg, parenDepthWithin(expr, off))
}

// wantedAfterValue words the error at off for a token that starts no value,
// when a comma or a subscript before it may already have read one. dash's
// grammar has no comma operator and reads `a[...]` as one token, so est()
// is then at that value's parenthesis depth and wants the next operator, or
// the `)` that closes the value's parenthesis. fallback is dash's word when
// no value was read.
func wantedAfterValue(expr string, off int) string {
	return valueLevelWord(expr, off, "expecting primary")
}

// valueLevelWord is dash's word at the parenthesis level est() is at after
// a comma or subscript read a value: the `)` of the parenthesis that level
// sits in, or the next operator at top level. fallback is the word when no
// value was read.
func valueLevelWord(expr string, off int, fallback string) string {
	depth, ok := valueDepth(expr, off)
	if !ok {
		return fallback
	}
	if depth > 0 {
		return "expecting ')'"
	}
	return "expecting EOF"
}

// valueDepth is the parenthesis depth dash's est() is at after it read a
// value: the depth at the first comma or name-subscript at or before off in
// expr, since dash's grammar reads a comma there as the end of a value and
// never returns to the enclosing level. ok is false when there is none.
// Measured with dash 0.5.12: `$(( (1 , @) ))` and `$(( (x[1] + [) ))` are
// `expecting ')'`, `$(( 1 , (2 +) ))` is `expecting EOF`.
func valueDepth(expr string, off int) (depth int, ok bool) {
	before := expr[:min(off+1, len(expr))]
	k := valueComma(before)
	// A malformed number is where dash stopped: it had read a value there,
	// before any comma or subscript after it is reached (`$(( 1 , 08 + ))`
	// is EOF at the `08`).
	if b := badNumberPos(before); b >= 0 && (k < 0 || b < k) {
		if j := firstSubscriptName(before); j < 0 || b < j {
			return parenDepth(before, b), true
		}
	}
	if k >= 0 {
		depth, ok = parenDepth(before, k), true
	}
	if j := firstSubscriptName(before); j >= 0 && (k < 0 || j < k) {
		depth, ok = parenDepth(before, j), true
	}
	return depth, ok
}

// valueComma is the position of the first comma in before that ends a
// value, or -1: dash's grammar has no comma operator, so a comma after a
// value is where est() stops, while one with no value before it (`$(( , 1 ))`
// or `$(( 1 + , ))`) leaves it expecting a primary.
func valueComma(before string) int {
	for k := range len(before) {
		if before[k] != ',' {
			continue
		}
		j := k - 1
		for j >= 0 && (before[j] == ' ' || before[j] == '\t') {
			j--
		}
		if j < 0 {
			return -1
		}
		c := before[j]
		if c == ']' || c == ')' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return k
		}
	}
	return -1
}

// firstSubscriptName is the position of the first `[` at or before the end
// of before that follows a name, or -1. dash reads `a[...]` as one token; a
// `[` after an operator or with nothing before it starts no subscript.
func firstSubscriptName(before string) int {
	for k := range len(before) {
		if before[k] != '[' {
			continue
		}
		j := k - 1
		for j >= 0 && (before[j] == ' ' || before[j] == '\t') {
			j--
		}
		if j < 0 {
			continue
		}
		c := before[j]
		if c == ']' || c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return k
		}
	}
	return -1
}

// parenDepthWithin is parenDepth counting a `(` at off itself.
func parenDepthWithin(expr string, off int) int {
	if off < len(expr) && expr[off] == '(' {
		return parenDepth(expr, off+1)
	}
	return parenDepth(expr, off)
}

// arithmWantedAfterOperator is dash's word for an operator with no value
// after it. Inside a parenthesis dash's grammar is waiting for its `)` where
// the token is a comma (`$(( (1,) ))`) and words the error against it; for a
// plain operator it wants the primary first (`$(( (1 +) ))`).
func arithmWantedAfterOperator(msg string, parens int) string {
	if parens > 0 && strings.Contains(msg, "`,`") {
		return "expecting ')'"
	}
	return "expecting primary"
}

// arithmWantedAfterName is dash's word for an assignment operator after
// something it cannot assign to. `++` and `--` there leave it expecting a
// primary. After a value it wants the `)` inside parentheses
// (`$(( (1 =) ))`) and the next operator outside ("expecting EOF"); with no
// value before the operator (`$(( (=) ))`) it wants a primary.
func arithmWantedAfterName(msg, expr string, off, parens int) string {
	if strings.Contains(msg, "`++`") || strings.Contains(msg, "`--`") {
		// A value read by a comma or subscript comes first: dash then
		// wants an operator, not a primary (`$(( x[1] ++ ))` is EOF).
		return wantedAfterValue(expr, off)
	}
	// A comma or subscript read a value first: dash's est() is at that
	// level and words the error there even right after a bare `(`
	// (`$(( 1 , ( = ) ))` is EOF, `$(( (1 , = ) ))` is `)`), while
	// without one a bare `(` still wants a primary.
	if arm, ok := trueArm(expr, off); ok {
		// dash words an error in a `?` arm as the token the arm still
		// needs: the `:` when est() has a value, else a primary. A comma or
		// subscript in the arm leaves est() at that value's level, so the
		// token is the `)` of the parenthesis it sits in instead
		// (`$(( 1 ? 2 , 3 = 4 : 5 ))` is `:`).
		if arm.parens > 0 {
			return "expecting ')'"
		}
		if arm.value {
			return "expecting ':'"
		}
		return "expecting primary"
	}
	before := strings.TrimRight(expr[:off], " \t")
	if depth, ok := valueDepth(expr, off); ok {
		if depth > 0 {
			return "expecting ')'"
		}
		return "expecting EOF"
	}
	if before == "" || before[len(before)-1] == '(' {
		return "expecting primary"
	}
	if parens > 0 {
		return "expecting ')'"
	}
	return "expecting EOF"
}

// arm is where dash's est() is after an error inside a `?` ternary's true
// arm.
type arm struct {
	parens int  // the parenthesis depth it is at, above the arm's own
	value  bool // a value was read there: it wants the `:`
}

// trueArm reports where dash's est() is when off in expr is inside the true
// arm of a `?` ternary, and false when it is not. dash's grammar has no
// comma operator and reads `a[...]` as one token, so a comma or subscript
// before the `?` leaves est() at that value's level: dash words the error as
// the operator it wants there, not as the arm's `:` (`$(( x[1] ? 2 = 3 ))`
// is EOF). A `(` opened inside the arm words its own `)` instead
// (`$(( 1 ? (2 = 3) : 4 ))` is `')'`), while one opened before the `?` does
// not (`$(( (1 ? 2 = 3 : 4) ))` is `':'`). Only the `?` and `:` of the level
// off is at count, so one inside an earlier parenthesis does not
// (`$(( (1 ? 2) ? 3 = 4 : 5 ))` is the outer arm).
func trueArm(expr string, off int) (a arm, ok bool) {
	seen := expr[:min(off+1, len(expr))]
	var open []int // depths of the `?` still waiting for their `:`
	d := 0
	for _, r := range seen {
		switch r {
		case '(':
			d++
		case ')':
			if d > 0 {
				d--
			}
		case '?':
			open = append(open, d)
		case ':':
			if n := len(open); n > 0 && open[n-1] == d {
				open = open[:n-1]
			}
		}
	}
	if len(open) == 0 {
		return arm{}, false
	}
	qdepth := open[len(open)-1]
	if d > qdepth {
		return arm{parens: d - qdepth, value: true}, true
	}
	// A comma or subscript before the `?` read a value at its level:
	// dash words the error there, not as the arm's `:`.
	q := qpos(expr, off)
	vd, at := valueDepthWithin(expr, q), valueAt(expr, q)
	if vd >= 0 && vd == qdepth && at >= 0 {
		return arm{}, false
	}
	return arm{parens: 0, value: true}, true
}

// valueAt is the position in expr of the first comma or name-subscript that
// valueDepth reads, or -1.
func valueAt(expr string, off int) int {
	before := expr[:min(off+1, len(expr))]
	at := -1
	if k := valueComma(before); k >= 0 {
		at = k
	}
	if j := firstSubscriptName(before); j >= 0 && (at < 0 || j < at) {
		at = j
	}
	return at
}

// qpos is the position of the `?` whose true arm off is in.
func qpos(expr string, off int) int {
	seen := expr[:min(off+1, len(expr))]
	d := 0
	last := -1
	for i, r := range seen {
		switch r {
		case '(':
			d++
		case ')':
			if d > 0 {
				d--
			}
		case '?':
			last = i
		}
	}
	return last
}

// valueDepthWithin is valueDepth counting a comma or `[` at off itself,
// with depth -1 when there is none.
func valueDepthWithin(expr string, off int) int {
	depth, ok := valueDepth(expr, off)
	if !ok {
		return -1
	}
	return depth
}

// afterBareParen reports whether only blanks stand between the last open
// parenthesis before off and off: dash has read no primary there, so it
// wants one rather than the `)`.
func afterBareParen(expr string, off int) bool {
	before := strings.TrimRight(expr[:off], " \t")
	k := strings.LastIndexByte(before, '(')
	return k >= 0 && strings.TrimSpace(before[k+1:]) == ""
}

// arithmJunkWord is dash's word for junk where it had read a value:
// inside a parenthesis its grammar waits for the `)` (`$(( (1 : 2) ))`),
// outside for an operator. A token that can start no primary is different:
// with no value read yet in that parenthesis dash wants one
// (`$(( ( @ 1 ) ))`). A comma or subscript read earlier decides the level
// dash's est() is at, even past a `(` opened afterwards (`$(( 1 , (@) ))`
// is `expecting EOF`). The error may name the `(` itself, which is open.
func arithmJunkWord(expr string, off, parens int) string {
	if depth, ok := valueDepth(expr, off); ok {
		if depth > 0 {
			return "expecting ')'"
		}
		return "expecting EOF"
	}
	if off < len(expr) && expr[off] == '(' {
		parens++
	}
	if parens == 0 {
		return "expecting EOF"
	}
	if !arithmStartsPrimary(expr, arithmOpenParen(expr, off)+1) {
		return "expecting primary"
	}
	return "expecting ')'"
}

// arithmOpenParen is the position of the innermost `(` open at off in expr,
// counting a `(` at off itself, or -1 when none is.
func arithmOpenParen(expr string, off int) int {
	if off < len(expr) && expr[off] == '(' {
		return off
	}
	return strings.LastIndexByte(expr[:off], '(')
}

// arithmStartsPrimary reports whether the first token at or after off in
// expr is one dash can begin a primary with: a number, a name, or another
// `(`. A token like `@` or `#` begins none, so dash wants a primary rather
// than the `)` that would follow a value.
func arithmStartsPrimary(expr string, off int) bool {
	for k := off; k < len(expr); k++ {
		c := expr[k]
		switch {
		case c == ' ' || c == '\t':
		case c >= '0' && c <= '9', c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c == '_', c == '(':
			return true
		default:
			return false
		}
	}
	return false
}

// parenDepth counts the parentheses open at off in expr.
func parenDepth(expr string, off int) int {
	depth := 0
	for _, r := range expr[:off] {
		switch r {
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		}
	}
	return depth
}

// ParenDepth counts the parentheses open at off in expr.
func ParenDepth(expr string, off int) int {
	return parenDepth(expr, off)
}

// WantsOperand reports whether prefix, the text of an arithmetic expression
// read so far, leaves dash's arithmetic lexer expecting an operand: a
// number or name is a value, an operator, `(`, `?` and `:` want one, a `)`
// ends a value, and anything else (`@`, `#`) starts no primary so one is
// still wanted. It words a quote (`expecting primary`, arithmQuoteError)
// and junk the parser could not place.
func WantsOperand(prefix string) bool {
	operand := true
	for i := 0; i < len(prefix); {
		c := prefix[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n':
			i++
		case c >= '0' && c <= '9':
			// A number: dash reads it as one token, and stops there when it
			// is malformed (`08`, `0x1g`): what follows is never reached.
			if n := badNumberLen(prefix[i:]); n > 0 {
				return false
			}
			for i < len(prefix) && (prefix[i] == '_' || prefix[i] >= '0' && prefix[i] <= '9' ||
				prefix[i] >= 'a' && prefix[i] <= 'z' || prefix[i] >= 'A' && prefix[i] <= 'Z') {
				i++
			}
			operand = false
		case c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_':
			// A name.
			for i < len(prefix) && (prefix[i] == '_' || prefix[i] >= '0' && prefix[i] <= '9' ||
				prefix[i] >= 'a' && prefix[i] <= 'z' || prefix[i] >= 'A' && prefix[i] <= 'Z') {
				i++
			}
			operand = false
		case c == ')':
			operand = false
			i++
		case c == '!' && i+1 < len(prefix) && prefix[i+1] == '=':
			operand = true
			i += 2
		case c == '(' || c == '?' || c == ':' || strings.IndexByte("+-*/%<>=&|^~!", c) >= 0:
			operand = true
			i++
		default:
			// A token that starts no primary: dash still expects one.
			i++
		}
	}
	return operand
}

// badNumberLen is the length of the number token at the start of s that
// dash's arithmetic lexer rejects, or 0: a bad digit in a base (`08`,
// `0x1g`), a `0x` with none, or a fractional part (`1.5`). dash reports the
// error there, having read a value, so the lexer never reads what follows it.
func badNumberLen(s string) int {
	n := 0
	for n < len(s) && (s[n] == '_' || s[n] >= '0' && s[n] <= '9' ||
		s[n] >= 'a' && s[n] <= 'z' || s[n] >= 'A' && s[n] <= 'Z') {
		n++
	}
	tok := s[:n]
	digits, base, bad := tok, 10, false
	if len(tok) > 1 && tok[0] == '0' {
		switch tok[1] {
		case 'x', 'X':
			digits, base = tok[2:], 16
			bad = digits == "" // `0x` with no digits
		default:
			digits, base = tok[1:], 8
		}
	}
	for i := 0; i < len(digits) && !bad; i++ {
		var d int
		switch c := digits[i]; {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'f':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			d = int(c-'A') + 10
		default:
			bad = true
		}
		if d >= base {
			bad = true
		}
	}
	// A `.` after the digits: dash reads a fraction and then has no operator.
	if !bad && n < len(s) && s[n] == '.' && n+1 < len(s) && s[n+1] >= '0' && s[n+1] <= '9' {
		bad = true
	}
	if !bad {
		return 0
	}
	return n
}

// badNumberPos is the position in before of the first malformed number, or -1.
func badNumberPos(before string) int {
	for i := 0; i < len(before); {
		if before[i] >= '0' && before[i] <= '9' {
			if n := badNumberLen(before[i:]); n > 0 {
				return i
			}
		}
		i++
	}
	return -1
}
