// Copyright (c) 2017, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

package expand

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"mvdan.cc/sh/v3/arithword"
	"mvdan.cc/sh/v3/internal"
	"mvdan.cc/sh/v3/syntax"
)

// TODO(v4): the arithmetic APIs should return int64, which is what Bash uses
// via intmax_t even on 32-bit systems, rather than the platform-dependent int.

// Arithm evaluates an arithmetic expression, such as the one in `$((expr))`.
//
// The config specifies shell expansion options; nil behaves the same as an
// empty config.
//
// Unlike in Bash, each word in expr is only expanded once evaluation reaches
// it, and is then evaluated as a separate expression.
func Arithm(cfg *Config, expr syntax.ArithmExpr) (int, error) {
	e := newExpander(cfg)
	defer e.release()
	return e.arithm(expr)
}

// arithmExp evaluates an expression within an expansion like $((expr)) or
// ${x:offset}, where any error is fatal, unlike in an arithmetic command.
func (e *expander) arithmExp(expr syntax.ArithmExpr) (int, error) {
	n, err := e.arithm(expr)
	return n, internal.Fatal(err)
}

// subscript evaluates the subscript of an indexed array element like a[i].
// Like in Bash, an error doing so is fatal, even in an arithmetic command.
func (e *expander) subscript(idx syntax.ArithmExpr) (int, error) {
	n, err := e.arithm(idx)
	// dash reads `a[...]` as one token: est() is then at the level the
	// subscript left it (and never moved back).
	if !e.estSet {
		e.estLevel, e.estSet = e.arithmParens, true
	}
	return n, internal.Fatal(err)
}

// arithmSource returns the text of an arithmetic expansion as written,
// between the opening "$((" and the closing "))" (or "$[" and "]"), or an
// empty string when the program's text is not available.
func (e *expander) arithmSource(ae *syntax.ArithmExp) string {
	if e.Source == "" {
		return ""
	}
	start, end := ae.Left.Offset(), ae.Right.Offset()
	if ae.Bracket {
		start += 2
	} else {
		start += 3
	}
	if start > end || end > uint(len(e.Source)) {
		return ""
	}
	return e.Source[start:end]
}

// arithmExpanded is arithmSource with the expansions in it replaced by what
// they expanded to, which is the text dash quotes in an arithmetic error:
// dash expands the whole expansion before it parses it, so `y=7; echo
// $(( 1 + $y @ ))` is `expecting EOF: " 1 + 7 @ "`. A word it cannot expand
// (an error, or a command substitution with nothing to run it) keeps its
// source text, and so does any expansion whose text dash quotes differently,
// since only the written text is known for certain.
func (e *expander) arithmExpanded(ae *syntax.ArithmExp) string {
	src := e.arithmSource(ae)
	if src == "" {
		return ""
	}
	var b strings.Builder
	last := int(ae.Left.Offset())
	if ae.Bracket {
		last += 2
	} else {
		last += 3
	}
	end := last + len(src)
	syntax.Walk(ae.X, func(node syntax.Node) bool {
		part, ok := node.(syntax.WordPart)
		if !ok {
			return true
		}
		switch part.(type) {
		case *syntax.ParamExp, *syntax.CmdSubst, *syntax.ArithmExp:
		default:
			return true
		}
		start := int(part.Pos().Offset())
		if start < last || start > end {
			return true
		}
		text, err := e.literal(&syntax.Word{Parts: []syntax.WordPart{part}})
		if err != nil || text == "" {
			return true
		}
		b.WriteString(e.Source[last:start])
		b.WriteString(text)
		last = int(part.End().Offset())
		return true
	})
	b.WriteString(e.Source[last:end])
	return b.String()
}

func (e *expander) arithm(expr syntax.ArithmExpr) (int, error) {
	// Each expansion is a fresh dash grammar: est() starts at its top
	// level. Nested evaluations (an operand, a subscript, a variable's
	// value) come back through arithm, so only depth 0 resets it.
	if e.depth == 0 {
		e.estLevel, e.estSet = 0, false
		e.arithmFrames = e.arithmFrames[:0]
	}
	e.depth++
	n, err := e.arithmExpr(expr)
	e.depth--
	return n, err
}

func (e *expander) arithmExpr(expr syntax.ArithmExpr) (int, error) {
	switch expr := expr.(type) {
	case *syntax.Word:
		prefix, quoted, err := e.arithmQuotePrefix(expr)
		if err != nil {
			return 0, internal.ArithmExpandError{Err: err}
		}
		if quoted {
			return 0, e.arithmQuoteError(prefix)
		}
		str, err := e.literal(expr)
		if err != nil {
			return 0, internal.ArithmExpandError{Err: err}
		}
		return e.arithmValue(str)
	case *syntax.ParenArithm:
		e.arithmParens++
		e.arithmFrames = append(e.arithmFrames, frameParen)
		n, err := e.arithm(expr.X)
		e.arithmFrames = e.arithmFrames[:len(e.arithmFrames)-1]
		e.arithmParens--
		return n, err
	case *syntax.UnaryArithm:
		switch expr.Op {
		case syntax.Inc, syntax.Dec:
			name, idx, oldStr, err := e.arithmVar(expr.X)
			if errors.Is(err, errNotVariable) {
				// Like Bash, --5 negates twice rather than decrementing.
				return e.arithm(expr.X)
			}
			if err != nil {
				return 0, err
			}
			old, err := arithmOldValue(oldStr)
			if err != nil {
				return 0, err
			}
			val := int64(old)
			if expr.Op == syntax.Inc {
				val++
			} else {
				val--
			}
			if err := e.assignElem(name, e.Env.Get(name), idx, strconv.FormatInt(val, 10)); err != nil {
				return 0, err
			}
			if expr.Post {
				return old, nil
			}
			return int(val), nil
		}
		val, err := e.arithm(expr.X)
		if err != nil {
			return 0, err
		}
		switch expr.Op {
		case syntax.Not:
			return oneIf(val == 0), nil
		case syntax.BitNegation:
			return ^val, nil
		case syntax.Plus:
			return val, nil
		case syntax.Minus:
			return -val, nil
		default:
			return 0, fmt.Errorf("unsupported unary arithmetic operator: %q", expr.Op)
		}
	case *syntax.BinaryArithm:
		switch expr.Op {
		case syntax.Assgn, syntax.AddAssgn, syntax.SubAssgn,
			syntax.MulAssgn, syntax.QuoAssgn, syntax.RemAssgn,
			syntax.AndAssgn, syntax.OrAssgn, syntax.XorAssgn,
			syntax.ShlAssgn, syntax.ShrAssgn:
			return e.assgnArit(expr)
		case syntax.TernQuest: // TernColon can't happen here
			cond, err := e.arithm(expr.X)
			if err != nil {
				return 0, err
			}
			b2 := expr.Y.(*syntax.BinaryArithm) // must have Op==TernColon
			// dash parses and evaluates in one descent: the true arm is
			// read with assignment() (and evaluated) before the `:` is
			// checked, and the false arm is read only after. An arm it
			// does not take is parsed without being evaluated, so junk
			// there is still an error while `1/0` is not.
			trueArm := func(eval bool) (int, error) {
				e.arithmFrames = append(e.arithmFrames, frameTrueArm)
				defer func() { e.arithmFrames = e.arithmFrames[:len(e.arithmFrames)-1] }()
				if eval {
					return e.arithm(b2.X)
				}
				return 0, e.arithmParseOnly(b2.X)
			}
			if cond != 0 {
				n, err := trueArm(true)
				if err != nil {
					return 0, err
				}
				return n, e.arithmParseOnly(b2.Y)
			}
			if _, err := trueArm(false); err != nil {
				return 0, err
			}
			return e.arithm(b2.Y)
		case syntax.AndArit, syntax.OrArit:
			// Like Bash, short-circuit the right operand.
			left, err := e.arithm(expr.X)
			if err != nil {
				return 0, err
			}
			if expr.Op == syntax.AndArit && left == 0 {
				return 0, e.arithmParseOnly(expr.Y)
			}
			if expr.Op == syntax.OrArit && left != 0 {
				return 1, e.arithmParseOnly(expr.Y)
			}
			right, err := e.arithm(expr.Y)
			if err != nil {
				return 0, err
			}
			return oneIf(right != 0), nil
		}
		left, err := e.arithm(expr.X)
		if err != nil {
			return 0, err
		}
		// dash has no comma operator: it stops at the comma, after the
		// left side was evaluated.
		if expr.Op == syntax.Comma {
			return 0, e.arithmContextError()
		}
		right, err := e.arithm(expr.Y)
		if err != nil {
			return 0, err
		}
		n, err := binArit(expr.Op, int64(left), int64(right))
		return int(n), err
	case *syntax.FlagsArithm, *syntax.CallArithm: // e.g. zsh's ${a[(r)b]} or abs(-5)
		return 0, fmt.Errorf("unsupported")
	default:
		panic(fmt.Sprintf("unexpected arithm expr: %T", expr))
	}
}

// arithmFrame is one enclosing construct of the arithmetic grammar while
// it is being evaluated: a parenthesis, or the true arm of a `?:` whose
// `:` has not been read yet. dash's grammar words an error at a comma by
// the innermost one: a parenthesis wants its `)`, the true arm wants the
// `:`, and at the top level it wants the end of the expression.
type arithmFrame int

const (
	frameParen arithmFrame = iota
	frameTrueArm
)

// arithmContextError is dash's word for the token it could not read as an
// operator: what the innermost enclosing construct expects after a value.
func (e *expander) arithmContextError() error {
	if n := len(e.arithmFrames); n > 0 {
		if e.arithmFrames[n-1] == frameTrueArm {
			return errors.New("expecting ':'")
		}
		return errors.New("expecting ')'")
	}
	return errors.New("expecting EOF")
}

func oneIf(b bool) int {
	if b {
		return 1
	}
	return 0
}

// arithmParseOnly walks an arithmetic expression dash would not evaluate,
// doing everything its parser does there and nothing its evaluator does:
// words are expanded, and the grammar of subscripts and assignment targets
// is checked, but no value is computed and no operator applied. dash parses
// the whole expression before evaluating any of it, so junk in the untaken
// arm of `&&`, `||` or `?:` is still an error, while `1/0` there is not.
// Measured with dash 0.5.12: `0 && $(echo @)` errors and `0 && ${x:=5}`
// assigns, but `0 && 1/0`, `0 && 1 << 100` and `0 && 9223372036854775808`
// are all 0; `0 && y` with y=1+2 is 0 while `0 && $y` is an error.
func (e *expander) arithmParseOnly(expr syntax.ArithmExpr) error {
	switch expr := expr.(type) {
	case *syntax.Word:
		prefix, quoted, err := e.arithmQuotePrefix(expr)
		if err != nil {
			return internal.ArithmExpandError{Err: err}
		}
		if quoted {
			return e.arithmQuoteError(prefix)
		}
		str, err := e.literal(expr)
		if err != nil {
			return internal.ArithmExpandError{Err: err}
		}
		return e.arithmStringParseOnly(str)
	case *syntax.ParenArithm:
		e.arithmParens++
		e.arithmFrames = append(e.arithmFrames, frameParen)
		err := e.arithmParseOnly(expr.X)
		e.arithmFrames = e.arithmFrames[:len(e.arithmFrames)-1]
		e.arithmParens--
		return err
	case *syntax.UnaryArithm:
		if expr.Op == syntax.Inc || expr.Op == syntax.Dec {
			_, _, _, err := e.arithmVar(expr.X)
			if errors.Is(err, errNotVariable) {
				return e.arithmParseOnly(expr.X)
			}
			return err
		}
		return e.arithmParseOnly(expr.X)
	case *syntax.BinaryArithm:
		switch expr.Op {
		case syntax.Assgn, syntax.AddAssgn, syntax.SubAssgn,
			syntax.MulAssgn, syntax.QuoAssgn, syntax.RemAssgn,
			syntax.AndAssgn, syntax.OrAssgn, syntax.XorAssgn,
			syntax.ShlAssgn, syntax.ShrAssgn:
			if _, _, _, err := e.arithmVar(expr.X); err != nil {
				return err
			}
			return e.arithmParseOnly(expr.Y)
		case syntax.TernQuest: // TernColon can't happen here
			if err := e.arithmParseOnly(expr.X); err != nil {
				return err
			}
			b2 := expr.Y.(*syntax.BinaryArithm) // must have Op==TernColon
			e.arithmFrames = append(e.arithmFrames, frameTrueArm)
			err := e.arithmParseOnly(b2.X)
			e.arithmFrames = e.arithmFrames[:len(e.arithmFrames)-1]
			if err != nil {
				return err
			}
			return e.arithmParseOnly(b2.Y)
		case syntax.Comma:
			if err := e.arithmParseOnly(expr.X); err != nil {
				return err
			}
			return e.arithmContextError()
		}
		if err := e.arithmParseOnly(expr.X); err != nil {
			return err
		}
		return e.arithmParseOnly(expr.Y)
	case *syntax.FlagsArithm, *syntax.CallArithm:
		return fmt.Errorf("unsupported")
	default:
		panic(fmt.Sprintf("unexpected arithm expr: %T", expr))
	}
}

// arithmParseError words a syntax error in an arithmetic expression held in
// a string as dash words it: the expanded text is parsed by dash's grammar
// before anything in it is evaluated, so the error is about the token it
// could not read, not about the value. arithword.ParseWord maps the parser's
// message to dash's word; when it knows none, the parser's own message is
// kept, naming the text that failed.
func (e *expander) arithmParseError(err error, str string) error {
	var perr syntax.ParseError
	if errors.As(err, &perr) {
		if word, ok := arithword.ParseWord(perr.Text, str, int(perr.Pos.Offset()), true); ok {
			return errors.New(word)
		}
	}
	var lerr syntax.LangError
	if errors.As(err, &lerr) {
		// A feature dash has no token for (`1.5`, `f(1)`): the parser
		// stopped where dash's lexer would have read the token.
		if word, ok := arithword.ParseWord(lerr.Feature, str, int(lerr.Pos.Offset()), true); ok {
			return errors.New(word)
		}
	}
	return fmt.Errorf("%s: arithmetic syntax error in expression", str)
}

// arithmStringParseOnly is [expander.arithmString] without the evaluation:
// a name is a value as it stands (its value is never expanded into an
// expression here), and an expanded text is parsed and checked by
// [expander.arithmParseOnly]. The tokenization errors are dash's, worded as
// in arithmString.
func (e *expander) arithmStringParseOnly(str string) error {
	str = strings.TrimSpace(str)
	if str == "" {
		return nil
	}
	if _, ok := parseArithmNum(str); ok {
		return nil
	}
	if e.arithmRecursion >= maxArithmRecursion {
		return fmt.Errorf("%s: expression recursion level exceeded", str)
	}
	e.arithmRecursion++
	defer func() { e.arithmRecursion-- }()
	if syntax.ValidName(str) {
		return nil
	}
	expr, err := e.parseArithm(str)
	if err != nil {
		return e.arithmParseError(err, str)
	}
	if !arithmValueExpr(expr) {
		return fmt.Errorf("%s: arithmetic syntax error: operand expected", str)
	}
	if word, ok := expr.(*syntax.Word); ok && word.Lit() == str {
		if e.estSet {
			if e.estLevel > 0 {
				return fmt.Errorf("expecting ')'")
			}
			return fmt.Errorf("expecting EOF")
		}
		if n := len(e.arithmFrames); n > 0 && e.arithmFrames[n-1] == frameTrueArm {
			return errors.New("expecting ':'")
		}
		if !dashArithmStarts(str) {
			return fmt.Errorf("expecting primary")
		}
		if e.arithmParens > 0 {
			return fmt.Errorf("expecting ')'")
		}
		return fmt.Errorf("expecting EOF")
	}
	return e.arithmParseOnly(expr)
}

// errNotVariable is returned by [expander.arithmVar] when an assignment or
// increment target is not a variable, such as in $((5=3)).
var errNotVariable = errors.New("attempted assignment to non-variable")

// maxArithmRecursion is the number of variables whose values may be
// evaluated as nested arithmetic expressions, like Bash's limit.
const maxArithmRecursion = 1024

// arithmValue evaluates a word in an arithmetic expression, which is a
// number or the name of a variable. Like in dash, a variable's value must be
// a number: `a='1+2'` is `Illegal number: 1+2` in `$((a*2))`, not 3, while
// an unset or empty variable is zero. The text of an expansion, like `$y`
// with y='1+2', is an expression instead: it is parsed before this point.
// A quoted word like `let "a = 1 + 2"` is an expression as well.
func (e *expander) arithmValue(str string) (int, error) {
	str = strings.TrimSpace(str)
	if syntax.ValidName(str) {
		value := strings.TrimSpace(e.envGet(str))
		if n, ok := dashArithmNum(value); ok {
			return int(n), nil
		}
		if value == "" {
			return 0, nil
		}
		return 0, fmt.Errorf("Illegal number: %s", value)
	}
	return e.arithmString(str, str)
}

// arithmOldValue converts the old value of an assignment or increment
// target as dash does: the value is one number, never a name to look up
// (`i=abc; abc=5; $((i+=1))` is `Illegal number: abc`, not 6), surrounding
// blanks are allowed, and a value outside int64 is an error rather than a
// wrapped one. The message quotes the value as written, blanks included.
func arithmOldValue(s string) (int, error) {
	if n, ok := dashArithmNum(s); ok {
		return int(n), nil
	}
	if strings.TrimSpace(s) == "" {
		return 0, nil
	}
	return 0, fmt.Errorf("Illegal number: %s", s)
}

// arithmString evaluates a string as an arithmetic expression, where token
// names it in errors: the variable holding the value, or the string itself.
func (e *expander) arithmString(str, token string) (int, error) {
	str = strings.TrimSpace(str)
	if str == "" {
		return 0, nil
	}
	if n, ok := parseArithmNum(str); ok {
		return int(n), nil // the common case, without parsing an expression
	}
	if e.arithmRecursion >= maxArithmRecursion {
		return 0, fmt.Errorf("%s: expression recursion level exceeded", token)
	}
	e.arithmRecursion++
	defer func() { e.arithmRecursion-- }()
	if err := e.arithmNameValueError(str); err != nil {
		return 0, err
	}
	expr, err := e.parseArithm(str)
	if err != nil {
		end := -1
		var perr syntax.ParseError
		if errors.As(err, &perr) {
			end = int(perr.Pos.Offset())
		}
		if nameErr := e.arithmPartialNameError(expr, end); nameErr != nil {
			return 0, nameErr
		}
		return 0, e.arithmParseError(err, str)
	}
	if !arithmValueExpr(expr) {
		return 0, fmt.Errorf("%s: arithmetic syntax error: operand expected", str)
	}
	if word, ok := expr.(*syntax.Word); ok && word.Lit() == str {
		// A single token which is neither a number nor a name: dash
		// tokenizes a number only as far as its digits are valid (`08`
		// is `0` then `8`), so junk after a primary makes it expect an
		// operator, and a token that starts nothing a primary can be
		// makes it expect one, in parentheses too. A token that starts
		// a primary leaves it waiting for the `)` there -- unless a
		// subscript already read a value: dash's est() is then at that
		// level whatever parenthesis was opened since
		// (`$(( x[1] + (08) ))` is EOF).
		if e.estSet {
			if e.estLevel > 0 {
				return 0, fmt.Errorf("expecting ')'")
			}
			return 0, fmt.Errorf("expecting EOF")
		}
		// In the true arm of a `?:` dash checks for the `:` before it
		// looks at what follows the value, so a bad token there is
		// worded against that check (`$(( 1 ? 08 : 2 ))`). A subscript
		// read first keeps est()'s wording, measured: `x[1] ? 08 : 2`
		// is EOF. A token that starts no primary is still worded as
		// the primary dash wanted, measured: `$(( 1 ? @ : 2 ))` and
		// `$(( 1 ? ! @ : 2 ))` are "expecting primary".
		if !dashArithmStarts(str) {
			return 0, fmt.Errorf("expecting primary")
		}
		if n := len(e.arithmFrames); n > 0 && e.arithmFrames[n-1] == frameTrueArm {
			return 0, errors.New("expecting ':'")
		}
		if e.arithmParens > 0 {
			return 0, fmt.Errorf("expecting ')'")
		}
		return 0, fmt.Errorf("expecting EOF")
	}
	return e.arithm(expr)
}

// dashArithmStarts reports whether s begins a number or a name token, which
// dash consumes as far as it can, leaving the rest of s as junk it reads as
// an expected operator. Anything else begins no primary at all.
func dashArithmStarts(s string) bool {
	if s == "" {
		return false
	}
	c := s[0]
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
}

// arithmQuotePrefix returns the arithmetic text of word before its first
// quote character, and whether one occurs. dash's arithmetic lexer reads a
// quote as a token that starts nothing: a word part quoted in the source
// is one, and an expansion whose value holds a quote reintroduces it as
// text (`$q` with q="'1'"). The text before it is what tells whether dash
// had already read a value there.
func (e *expander) arithmQuotePrefix(word *syntax.Word) (string, bool, error) {
	var prefix strings.Builder
	for _, part := range word.Parts {
		switch part := part.(type) {
		case *syntax.SglQuoted, *syntax.DblQuoted:
			return prefix.String(), true, nil
		case *syntax.Lit:
			prefix.WriteString(part.Value)
		default:
			text, err := e.literal(&syntax.Word{Parts: []syntax.WordPart{part}})
			if err != nil {
				return "", false, err
			}
			if i := strings.IndexByte(text, '\''); i >= 0 {
				prefix.WriteString(text[:i])
				return prefix.String(), true, nil
			}
			if i := strings.IndexByte(text, '"'); i >= 0 {
				prefix.WriteString(text[:i])
				return prefix.String(), true, nil
			}
			prefix.WriteString(text)
		}
	}
	return prefix.String(), false, nil
}

// arithmQuoteError is dash's word for a quote in an arithmetic expression.
// A comma or subscript that read a value first leaves est() at its level,
// and that level words the error whatever came since. Otherwise the text
// before the quote says what dash had: an operand still expected (after an
// operator, a `(`, a `?` or a `:`) is the primary it wanted, and a value
// read is junk after a value, worded by the innermost construct -- `)` in
// parentheses, `:` in a true arm, else EOF. Measured with dash 0.5.12:
// `1'2'` is EOF, `( 1'2' )` is `)`, `1 ? 2'2' : 3` is `:`, `1 + '2'` and
// `( '1' )` are primary, and `$y'2'` with y="1 +" is primary because dash
// reads the expansion's text as operators too.
func (e *expander) arithmQuoteError(prefix string) error {
	if e.estSet {
		if e.estLevel > 0 {
			return errors.New("expecting ')'")
		}
		return errors.New("expecting EOF")
	}
	if arithword.WantsOperand(prefix) {
		return errors.New("expecting primary")
	}
	return e.arithmContextError()
}

// dashArithmNum parses a variable's value as dash does: a number that fits
// in an int64, in decimal, octal (a leading zero), hexadecimal (0x or 0X),
// or binary (0b or 0B), with an optional sign and surrounding blanks.
// Anything else is not a number: dash calls it "Illegal number" and exits.
func dashArithmNum(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	neg := false
	switch {
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	case strings.HasPrefix(s, "-"):
		neg = true
		s = s[1:]
	}
	base := uint64(10)
	switch {
	case strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X"):
		base, s = 16, s[2:]
	case strings.HasPrefix(s, "0b") || strings.HasPrefix(s, "0B"):
		base, s = 2, s[2:]
	case strings.HasPrefix(s, "0") && len(s) > 1:
		base, s = 8, s[1:]
	}
	if s == "" {
		return 0, false
	}
	var u uint64
	for i := range len(s) {
		c := s[i]
		var d uint64
		switch {
		case c >= '0' && c <= '9':
			d = uint64(c - '0')
		case base == 16 && c >= 'a' && c <= 'f':
			d = uint64(c-'a') + 10
		case base == 16 && c >= 'A' && c <= 'F':
			d = uint64(c-'A') + 10
		default:
			return 0, false
		}
		if d >= base || u > (math.MaxUint64-d)/base {
			return 0, false
		}
		u = u*base + d
	}
	if neg {
		if u > math.MaxInt64+1 {
			return 0, false
		}
		return -int64(u), true
	}
	if u > math.MaxInt64 {
		return 0, false
	}
	return int64(u), true
}

// arithmValueExpr reports whether expr, parsed from a variable's value,
// contains no expansions like $y or $(cmd), which Bash does not perform
// on values, except within an array subscript like a[i].
func arithmValueExpr(expr syntax.ArithmExpr) bool {
	switch expr := expr.(type) {
	case *syntax.Word:
		for _, part := range expr.Parts {
			switch part := part.(type) {
			case *syntax.Lit:
			case *syntax.ParamExp:
				if !part.Short || part.Index == nil || part.Dollar.IsValid() {
					return false // only a[i], whose subscript may expand
				}
			default:
				return false
			}
		}
		return true
	case *syntax.ParenArithm:
		return arithmValueExpr(expr.X)
	case *syntax.UnaryArithm:
		return arithmValueExpr(expr.X)
	case *syntax.BinaryArithm:
		return arithmValueExpr(expr.X) && arithmValueExpr(expr.Y)
	}
	return false
}

// parseArithmNum parses a number in an arithmetic expression according to
// dash's rules: decimal, octal with a leading zero, hexadecimal (0x or 0X),
// or binary (0b or 0B), with an optional sign.
// Like in Bash, a number too large for 64 bits wraps around.
// BASE#DIGITS (Bash's 2#101) is not a number: dash reads `2#101` as 2 and
// then the junk `#101`, so it is left to the expression parser, which words
// it as dash does ("expecting EOF").
// ok is false when s is not a valid number.
func parseArithmNum(s string) (n int64, ok bool) {
	neg := false
	switch {
	case strings.HasPrefix(s, "+"):
		s = s[1:]
	case strings.HasPrefix(s, "-"):
		neg = true
		s = s[1:]
	}
	base := uint64(10)
	switch {
	case strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X"):
		base = 16
		s = s[2:]
	case strings.HasPrefix(s, "0b") || strings.HasPrefix(s, "0B"):
		// A binary number, such as a variable's value 0b101: dash reads
		// it as base 2 (5).
		base = 2
		s = s[2:]
	case strings.HasPrefix(s, "0") && len(s) > 1:
		base = 8
		s = s[1:]
	}
	if s == "" {
		return 0, false
	}
	var u uint64
	for i := range len(s) {
		d, ok := arithmDigit(s[i], base)
		if !ok {
			return 0, false
		}
		u = u*base + d
	}
	n = int64(u)
	if neg {
		n = -n
	}
	return n, true
}

// arithmDigit returns the value of a digit in the given base, using Bash's
// digit set: 0-9, a-z, A-Z, "@", and "_". Up to base 36, letters are
// case-insensitive; above it, uppercase letters follow lowercase ones.
func arithmDigit(c byte, base uint64) (uint64, bool) {
	var d uint64
	switch {
	case c >= '0' && c <= '9':
		d = uint64(c - '0')
	case c >= 'a' && c <= 'z':
		d = uint64(c-'a') + 10
	case c >= 'A' && c <= 'Z':
		d = uint64(c-'A') + 10
		if base > 36 {
			d += 26
		}
	case c == '@':
		d = 62
	case c == '_':
		d = 63
	default:
		return 0, false
	}
	return d, d < base
}

// arithmVar resolves an arithmetic assignment target like x or a[i] into
// a variable name with any nameref followed, a subscript which is nil for
// x, and its current value as a string, which [expander.arithmValue] can
// evaluate. The subscript is evaluated once, as it may have side effects
// like a[i++].
func (e *expander) arithmVar(expr syntax.ArithmExpr) (string, syntax.ArithmExpr, string, error) {
	word, _ := expr.(*syntax.Word)
	if word == nil {
		return "", nil, "", errNotVariable
	}
	var pe *syntax.ParamExp
	if len(word.Parts) == 1 {
		pe, _ = word.Parts[0].(*syntax.ParamExp)
	}
	name := word.Lit()
	if pe != nil && pe.Index != nil {
		name = pe.Param.Value
	} else if !syntax.ValidName(name) {
		return "", nil, "", errNotVariable
	}
	vr := e.Env.Get(name)
	if n, v := vr.Resolve(e.Env); n != "" {
		name, vr = n, v
	}
	var idx syntax.ArithmExpr
	if pe != nil && pe.Index != nil {
		switch lit := nodeLit(pe.Index); lit {
		case "@", "*":
			return "", nil, "", fmt.Errorf("%s[%s]: bad array subscript", name, lit)
		}
		var key string
		if vr.Kind == Associative {
			var err error
			if key, err = e.assocKey(pe.Index); err != nil {
				return "", nil, "", internal.ArithmExpandError{Err: err}
			}
		} else {
			i, err := e.subscript(pe.Index)
			if err != nil {
				return "", nil, "", err
			}
			key = strconv.Itoa(i)
		}
		idx = &syntax.Word{Parts: []syntax.WordPart{&syntax.SglQuoted{Value: key}}}
	}
	str, _, err := e.varInd(vr, idx)
	return name, idx, str, err
}

func (e *expander) assgnArit(b *syntax.BinaryArithm) (int, error) {
	name, idx, oldStr, err := e.arithmVar(b.X)
	if err != nil {
		return 0, err
	}
	arg, err := e.arithm(b.Y)
	if err != nil {
		return 0, err
	}
	val := int64(arg)
	if b.Op != syntax.Assgn {
		// A plain assignment does not need the old value.
		old, err := arithmOldValue(oldStr)
		if err != nil {
			return 0, err
		}
		if val, err = binArit(assgnBinOp(b.Op), int64(old), val); err != nil {
			return 0, err
		}
	}
	// Get the variable again, as evaluating an expression like
	// a[0] = (a[1] = 5) may have modified other elements.
	if err := e.assignElem(name, e.Env.Get(name), idx, strconv.FormatInt(val, 10)); err != nil {
		return 0, err
	}
	return int(val), nil
}

// assgnBinOp returns the binary operator applied by an assignment operator
// such as `+=`.
func assgnBinOp(op syntax.BinAritOperator) syntax.BinAritOperator {
	switch op {
	case syntax.AddAssgn:
		return syntax.Add
	case syntax.SubAssgn:
		return syntax.Sub
	case syntax.MulAssgn:
		return syntax.Mul
	case syntax.QuoAssgn:
		return syntax.Quo
	case syntax.RemAssgn:
		return syntax.Rem
	case syntax.AndAssgn:
		return syntax.And
	case syntax.OrAssgn:
		return syntax.Or
	case syntax.XorAssgn:
		return syntax.Xor
	case syntax.ShlAssgn:
		return syntax.Shl
	case syntax.ShrAssgn:
		return syntax.Shr
	}
	panic(fmt.Sprintf("unexpected assignment operator: %q", op))
}

// binArit evaluates a binary operator in int64, as assignments store
// the full result even where int is 32 bits wide.
func binArit(op syntax.BinAritOperator, x, y int64) (int64, error) {
	switch op {
	case syntax.Add:
		return x + y, nil
	case syntax.Sub:
		return x - y, nil
	case syntax.Mul:
		return x * y, nil
	case syntax.Quo:
		if y == 0 {
			return 0, fmt.Errorf("division by zero")
		}
		return x / y, nil
	case syntax.Rem:
		if y == 0 {
			return 0, fmt.Errorf("division by zero")
		}
		return x % y, nil
	case syntax.Eql:
		return int64(oneIf(x == y)), nil
	case syntax.Gtr:
		return int64(oneIf(x > y)), nil
	case syntax.Lss:
		return int64(oneIf(x < y)), nil
	case syntax.Neq:
		return int64(oneIf(x != y)), nil
	case syntax.Leq:
		return int64(oneIf(x <= y)), nil
	case syntax.Geq:
		return int64(oneIf(x >= y)), nil
	case syntax.And:
		return x & y, nil
	case syntax.Or:
		return x | y, nil
	case syntax.Xor:
		return x ^ y, nil
	case syntax.Shr:
		// dash shifts a C intmax_t: a count of 64 or more is masked to
		// the low 6 bits (1 << 64 is 1, 1 >> 64 is 1), never saturated.
		return x >> (uint(y) & 63), nil
	case syntax.Shl:
		return x << (uint(y) & 63), nil
	case syntax.Comma:
		// x is executed but its result discarded
		return y, nil
	default:
		return 0, fmt.Errorf("unsupported binary arithmetic operator: %q", op)
	}
}

// arithmNamePrefix returns the variable name at the start of s, if any:
// dash's arithmetic lexer reads a name as far as its characters go and
// converts its value as the operand, even when more text follows it.
func arithmNamePrefix(s string) string {
	i := 0
	for i < len(s) {
		c := s[i]
		if c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 0 && c >= '0' && c <= '9' {
			i++
			continue
		}
		break
	}
	return s[:i]
}

// arithmNameValueError is dash's fatal error when s starts with a name whose
// value is not a number: dash's lexer reads the name as far as its characters
// go and converts its value as the operand before it reads the next token,
// so `x[1]`, `x 1` and `x"1"` with x=abc are all `Illegal number: abc` (an
// unset or empty name is zero, and a number leaves the rest to the grammar).
func (e *expander) arithmNameValueError(s string) error {
	name := arithmNamePrefix(s)
	if name == "" {
		return nil
	}
	value := strings.TrimSpace(e.envGet(name))
	if _, ok := dashArithmNum(value); ok || value == "" {
		return nil
	}
	return fmt.Errorf("Illegal number: %s", value)
}

// PartialNameError walks the part of an expression the parser read before it
// failed, as dash evaluates it, and reports the error dash would have hit:
// `Illegal number` for a name whose value is not a number, a division by
// zero, or a read-only assignment target. The parser gives up
// mid-expression (`x[1]`, `1 + x[1]`) but returns what it read; dash parses
// and evaluates in one descent, so it has already evaluated that part. end
// is the offset the parser stopped at (the error's position); a node
// reaching past it was not read whole. cfg is the expansion's environment,
// which is the shell's live variables. A nil expr reports nothing.
func PartialNameError(cfg *Config, expr syntax.ArithmExpr, end int) error {
	if expr == nil {
		return nil
	}
	e := newExpander(cfg)
	defer e.release()
	e.partialEnd = end
	_, _, err := e.arithmPartialExpr(expr, true)
	return err
}

// arithmPartialNameError is dash's fatal error when the parser gave up after
// reading a name whose value is not a number: dash parses and evaluates in
// one descent, converting a name as soon as its primary is reduced, so
// `x[1]`, `1 + x[1]` and `1 && x[1]` with x=abc are all `Illegal number: abc`
// while `0 && x[1]` is still a parse error (the untaken arm is only parsed).
// The parser returns the part it did read with its error; this walks that
// part in dash's evaluation order and converts only what dash would have.
// end is the offset the parser stopped at; a node reaching past it was not
// read whole.
func (e *expander) arithmPartialNameError(expr syntax.ArithmExpr, end int) error {
	if expr == nil {
		return nil
	}
	e.partialEnd = end
	_, _, err := e.arithmPartialExpr(expr, true)
	return err
}

// partialReadWhole reports whether n ended at or before the parser's error,
// so dash would have finished reading it and evaluated it.
func (e *expander) partialReadWhole(n syntax.Node) bool {
	if n == nil {
		return false
	}
	if e.partialEnd <= 0 {
		return true
	}
	defer func() { recover() }() // a half-built node has no end
	return int(n.End().Offset()) <= e.partialEnd
}

// partialComplete reports whether dash read n whole as a value before the
// parse error, so it would have finished evaluating it and gone on to
// assign: a number or name, a subscript, a whole parenthesized or binary
// expression. In `i = 1 2` the right side is complete (dash assigns, then
// chokes on `2`), while in `i = @ 2`, `i = 1 +`, `i = (1 2)` and
// `i = 1 ? 2` it is not, and dash reports the parse error alone.
func (e *expander) partialComplete(n syntax.ArithmExpr) bool {
	if n == nil {
		return false
	}
	if !e.partialReadWhole(n) {
		return false
	}
	switch n := n.(type) {
	case *syntax.Word:
		str, err := e.literal(n)
		if err != nil {
			return false
		}
		str = strings.TrimSpace(str)
		if syntax.ValidName(str) {
			return true
		}
		if _, ok := parseArithmNum(str); ok {
			return true
		}
		// A subscript is read (and its value taken) as part of the token.
		for _, part := range n.Parts {
			if pe, ok := part.(*syntax.ParamExp); ok && pe.Index != nil {
				return true
			}
		}
		return false
	case *syntax.ParenArithm:
		return e.partialComplete(n.X)
	case *syntax.UnaryArithm:
		return e.partialComplete(n.X)
	case *syntax.BinaryArithm:
		if n.Op == syntax.TernQuest {
			b2, ok := n.Y.(*syntax.BinaryArithm)
			return ok && b2.Op == syntax.TernColon &&
				e.partialComplete(n.X) && e.partialComplete(b2.X) && e.partialComplete(b2.Y)
		}
		return e.partialComplete(n.X) && e.partialComplete(n.Y)
	}
	return false
}

// arithmPartialExpr evaluates the part of an expression the parser read, for
// [expander.arithmPartialNameError]: it returns the value when it is known
// (a number, or a name whose value is one) and whether it is, reporting
// `Illegal number` for a name whose value is not a number or a division by
// zero, the errors dash hits while evaluating. eval is false in an arm dash
// only parses. Nothing is assigned. A read-only assignment target is
// reported only when the whole assignment was read.
func (e *expander) arithmPartialExpr(expr syntax.ArithmExpr, eval bool) (int, bool, error) {
	unknown := func() (int, bool, error) { return 0, false, nil }
	switch expr := expr.(type) {
	case *syntax.Word:
		if !eval {
			return unknown()
		}
		str, err := e.literal(expr)
		if err != nil {
			return unknown()
		}
		str = strings.TrimSpace(str)
		if syntax.ValidName(str) {
			value := strings.TrimSpace(e.envGet(str))
			if n, ok := dashArithmNum(value); ok {
				return int(n), true, nil
			}
			if value == "" {
				return 0, true, nil
			}
			return 0, false, fmt.Errorf("Illegal number: %s", value)
		}
		if n, ok := parseArithmNum(str); ok {
			return int(n), true, nil
		}
		return unknown()
	case *syntax.ParenArithm:
		return e.arithmPartialExpr(expr.X, eval)
	case *syntax.UnaryArithm:
		val, ok, err := e.arithmPartialExpr(expr.X, eval)
		if err != nil || !ok || !eval {
			return 0, false, err
		}
		switch expr.Op {
		case syntax.Not:
			return oneIf(val == 0), true, nil
		case syntax.BitNegation:
			return ^val, true, nil
		case syntax.Plus:
			return val, true, nil
		case syntax.Minus:
			return -val, true, nil
		}
		return unknown()
	case *syntax.BinaryArithm:
		switch expr.Op {
		case syntax.AndArit, syntax.OrArit:
			left, ok, err := e.arithmPartialExpr(expr.X, eval)
			if err != nil || !ok || !eval {
				return 0, false, err
			}
			if expr.Op == syntax.AndArit && left == 0 || expr.Op == syntax.OrArit && left != 0 {
				// dash short-circuits: the right side is only parsed.
				if _, _, err := e.arithmPartialExpr(expr.Y, false); err != nil {
					return 0, false, err
				}
				if expr.Op == syntax.AndArit {
					return 0, true, nil
				}
				return 1, true, nil
			}
			right, ok, err := e.arithmPartialExpr(expr.Y, true)
			if err != nil || !ok {
				return 0, false, err
			}
			return oneIf(right != 0), true, nil
		case syntax.TernQuest: // TernColon can't happen here
			cond, ok, err := e.arithmPartialExpr(expr.X, eval)
			if err != nil || !ok || !eval {
				return 0, false, err
			}
			b2, ok := expr.Y.(*syntax.BinaryArithm)
			if !ok || b2.Op != syntax.TernColon {
				return unknown()
			}
			if cond != 0 {
				if _, _, err := e.arithmPartialExpr(b2.X, true); err != nil {
					return 0, false, err
				}
				return e.arithmPartialExpr(b2.Y, false)
			}
			if _, _, err := e.arithmPartialExpr(b2.X, false); err != nil {
				return 0, false, err
			}
			return e.arithmPartialExpr(b2.Y, true)
		case syntax.Assgn:
			// dash evaluates the right side first and assigns after it,
			// so an error there wins, and only then is a read-only
			// target reported. A target that is a plain name keeps its
			// value: `i = 1 2` with i=abc is a parse error in dash, not
			// `Illegal number`. The assignment is only reached when the
			// parser read it whole: in `i = 1 +` it stopped inside the
			// right side and dash reports that first.
			_, _, err := e.arithmPartialExpr(expr.Y, eval)
			if err != nil {
				return 0, false, err
			}
			// The target is assigned, and checked, only after the right
			// side was read whole and evaluated: in `i = 1 +` dash
			// reports the parse error, not the read-only name.
			if !eval || !e.partialComplete(expr.Y) {
				return 0, false, nil
			}
			if name, _, _, nameErr := e.arithmVar(expr.X); nameErr == nil {
				if vr := e.Env.Get(name); vr.ReadOnly {
					return 0, false, fmt.Errorf("%s: is read only", name)
				}
			}
			return 0, false, nil
		case syntax.AddAssgn, syntax.SubAssgn, syntax.MulAssgn,
			syntax.QuoAssgn, syntax.RemAssgn, syntax.AndAssgn,
			syntax.OrAssgn, syntax.XorAssgn, syntax.ShlAssgn, syntax.ShrAssgn:
			// dash reads the target's old value, evaluates the right
			// side, then assigns: an error there wins over a read-only
			// target (`i += 1/0`), while a parse error inside it does
			// not (`i += 1 +`).
			name, _, _, nameErr := e.arithmVar(expr.X)
			if _, _, err := e.arithmPartialExpr(expr.Y, eval); err != nil {
				return 0, false, err
			}
			if !eval || !e.partialComplete(expr.Y) {
				return 0, false, nil
			}
			if nameErr == nil {
				if vr := e.Env.Get(name); vr.ReadOnly {
					return 0, false, fmt.Errorf("%s: is read only", name)
				}
			}
			return 0, false, nil
		}
		left, lok, err := e.arithmPartialExpr(expr.X, eval)
		if err != nil {
			return 0, false, err
		}
		right, rok, err := e.arithmPartialExpr(expr.Y, eval)
		if err != nil {
			return 0, false, err
		}
		if !eval || !lok || !rok {
			return unknown()
		}
		n, err := binArit(expr.Op, int64(left), int64(right))
		if err != nil {
			return 0, false, err
		}
		return int(n), true, nil
	}
	return unknown()
}
