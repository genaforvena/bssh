// Copyright (c) 2017, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

package interp

import (
	"fmt"

	"mvdan.cc/sh/v3/syntax"
)

const illegalTok = 0

// maxTestNesting is how deeply test expressions may be nested, such as via
// many "!" arguments, so that a long list of arguments cannot overflow the
// Go stack.
const maxTestNesting = 10_000

// testParser reads a [ expression the way dash's src/bltin/test.c does: not
// as a precedence grammar, but as t_wp, a cursor into argv moved by the
// recursive oexpr/aexpr/nexpr/primary, with t_lex deciding for each word
// whether it is an operator or an operand. The word list is exactly dash's
// argv, so the leftover-word error names t_wp[0], the word the parse
// stopped on, not the one after it.
type testParser struct {
	args []string
	i    int // dash's t_wp

	depth  int
	failed bool // an error was reported; dash reported one and stopped

	err func(err error)
}

func (p *testParser) errf(format string, a ...any) {
	if p.failed {
		return
	}
	p.failed = true
	p.err(fmt.Errorf(format, a...))
}

// at is tp[0] in dash: a word, or missing.
func (p *testParser) at(tp int) (string, bool) {
	if tp < 0 || tp >= len(p.args) {
		return "", false
	}
	return p.args[tp], true
}

// expandedWord returns a word for an argument which was already expanded,
// so that expanding it again keeps it as-is, including any backslashes.
func expandedWord(s string) *syntax.Word {
	return &syntax.Word{Parts: []syntax.WordPart{&syntax.SglQuoted{Value: s}}}
}

// testTok is one word read the way dash's t_lex reads it: an operator (op is
// its text) or an operand (word). The zero value is EOI.
type testTok struct {
	op   string
	word syntax.TestExpr
}

func (t testTok) eoi() bool { return t.op == "" && t.word == nil }

// classicTest is dash's testcmd: it strips a leading "!" (or a whole
// "( ... )"), evaluates the rest, and reports leftover words.
func (p *testParser) classicTest() syntax.TestExpr {
	res := true
	start := 0
	for {
		p.i = start
		argc := len(p.args) - start
		if argc < 1 {
			// dash: argv++ with argc 0 returns res, which starts at
			// 1 (failure) and a leading "!" clears: [ ] and bare
			// test are false. res here is the opposite of dash's,
			// true meaning success.
			return boolExpr(!res)
		}
		switch argc {
		case 3:
			if op := testBinaryOp(p.args[start+1]); op != illegalTok && op != syntax.AndTest && op != syntax.OrTest {
				// dash jumps to eval with n = OPERAND: the middle
				// word is never re-read as an operator, primary
				// compares through its ordinary t_lex(t_wp+1).
				return p.eval(testTok{word: expandedWord(p.args[start])}, res)
			}
			fallthrough
		case 4:
			if p.args[start] == "(" && p.args[start+argc-1] == ")" {
				// dash: argv[--argc] = NULL; argv++; argc--;
				p.args = p.args[:start+argc-1]
				start++
				continue
			} else if p.args[start] == "!" {
				// dash sets res = 0 and rechecks, so a leading "!"
				// is not toggled, it makes the result the negation.
				res = false
				start++
				continue
			}
		}
		return p.eval(p.lex(start), res)
	}
}

// eval is dash's "t_wp = argv; res ^= oexpr(n); ... return res": a leading
// "(" and ")" having been stripped, the leftover check follows.
func (p *testParser) eval(n testTok, res bool) syntax.TestExpr {
	expr := p.oexpr(n)
	if !res {
		// res ^= o: with res false the result is o, with res true
		// it is !o.
		expr = &syntax.UnaryTest{Op: syntax.TsNot, X: expr}
	}
	if p.failed {
		return expr
	}
	if _, ok := p.at(p.i); ok {
		if _, ok := p.at(p.i + 1); ok {
			w, _ := p.at(p.i)
			if w == "" {
				p.errf("unexpected operator")
			} else {
				p.errf("%s: unexpected operator", w)
			}
		}
	}
	return expr
}

// boolExpr is dash's return of the integer res: true is a non-empty word,
// false the empty word.
func boolExpr(b bool) syntax.TestExpr {
	if b {
		return expandedWord("x")
	}
	return expandedWord("")
}

// lex is dash's t_lex(tp): a word from the operator table is an operator,
// except that a unary operator is an operand when isoperand says so, and a
// lone "(" is an operand too.
func (p *testParser) lex(tp int) testTok {
	s, ok := p.at(tp)
	if !ok {
		return testTok{}
	}
	if isUnaryOp(s) && p.isoperand(tp) {
		return testTok{word: expandedWord(s)}
	}
	if s == "(" {
		if _, next := p.at(tp + 1); !next {
			return testTok{word: expandedWord(s)}
		}
	}
	if isUnaryOp(s) || testBinaryOp(s) != illegalTok || s == ")" || s == "!" || s == "(" {
		return testTok{op: s}
	}
	return testTok{word: expandedWord(s)}
}

// isoperand is dash's isoperand: true when a unary operator at tp should be
// read as an operand. A word after it which is a binary operator makes it an
// operator ([ -e = x ] compares), -a and -o do not count.
func (p *testParser) isoperand(tp int) bool {
	s, ok := p.at(tp + 1)
	if !ok {
		return true
	}
	if _, ok := p.at(tp + 2); !ok {
		return false
	}
	op := testBinaryOp(s)
	return op != illegalTok && op != syntax.AndTest && op != syntax.OrTest
}

// oexpr is dash's oexpr: -o, left to right.
func (p *testParser) oexpr(n testTok) syntax.TestExpr {
	expr := p.aexpr(n)
	for !p.failed {
		if _, ok := p.at(p.i); !ok {
			break
		}
		if p.lex(p.i+1).op != "-o" {
			break
		}
		p.i += 2
		expr = &syntax.BinaryTest{Op: syntax.OrTest, X: expr, Y: p.aexpr(p.lex(p.i))}
	}
	return expr
}

// aexpr is dash's aexpr: -a binds tighter than -o, left to right.
func (p *testParser) aexpr(n testTok) syntax.TestExpr {
	expr := p.nexpr(n)
	for !p.failed {
		if _, ok := p.at(p.i); !ok {
			break
		}
		if p.lex(p.i+1).op != "-a" {
			break
		}
		p.i += 2
		expr = &syntax.BinaryTest{Op: syntax.AndTest, X: expr, Y: p.nexpr(p.lex(p.i))}
	}
	return expr
}

// nexpr is dash's nexpr: "!" negates the rest, recursively.
func (p *testParser) nexpr(n testTok) syntax.TestExpr {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxTestNesting {
		p.errf("nesting is deeper than %d levels", maxTestNesting)
		return expandedWord("")
	}
	if n.op != "!" {
		return p.primary(n)
	}
	n = p.lex(p.i + 1)
	if !n.eoi() {
		p.i++
	}
	return &syntax.UnaryTest{Op: syntax.TsNot, X: p.nexpr(n)}
}

// primary is dash's primary: a parenthesised expression, a unary test, a
// binary comparison or a lone word.
func (p *testParser) primary(n testTok) syntax.TestExpr {
	if p.failed || n.eoi() {
		return expandedWord("") // EOI: missing expression
	}
	if n.op == "(" {
		p.i++
		nn := p.lex(p.i)
		if nn.op == ")" {
			return expandedWord("") // missing expression
		}
		res := p.oexpr(nn)
		p.i++
		if p.lex(p.i).op != ")" {
			p.errf("closing paren expected")
		}
		return &syntax.ParenTest{X: res}
	}
	if isUnaryOp(n.op) {
		p.i++
		arg, ok := p.at(p.i)
		if !ok {
			p.errf("%s: argument expected", n.op)
			return &syntax.UnaryTest{Op: testUnaryOp(n.op), X: expandedWord("")}
		}
		return &syntax.UnaryTest{Op: testUnaryOp(n.op), X: expandedWord(arg)}
	}
	// dash: if (t_lex(t_wp + 1), t_wp_op && op_type == BINOP) binop().
	// Only a real binary operator compares; -a and -o do not.
	if next := p.lex(p.i + 1); !next.eoi() {
		if op := testBinaryOp(next.op); op != illegalTok && op != syntax.AndTest && op != syntax.OrTest {
			left, _ := p.at(p.i)
			p.i++
			p.i++
			y, ok := p.at(p.i)
			if !ok {
				p.errf("%s: argument expected", next.op)
				return &syntax.BinaryTest{Op: op, X: expandedWord(left), Y: expandedWord("")}
			}
			return &syntax.BinaryTest{Op: op, X: expandedWord(left), Y: expandedWord(y)}
		}
	}
	left, _ := p.at(p.i)
	return expandedWord(left)
}

// isUnaryOp reports whether dash's operator table has s as a UNOP. Unlike
// testUnaryOp it excludes "!", "(" and "-a": in dash those are not unary
// operators, and classic mode must not inherit bash's unary -a.
func isUnaryOp(s string) bool {
	op := testUnaryOp(s)
	return op != illegalTok && op != syntax.TsNot && op != syntax.TsParen && s != "-a"
}

// testUnaryOp is an exact copy of syntax's.
func testUnaryOp(val string) syntax.UnTestOperator {
	switch val {
	case "!":
		return syntax.TsNot
	case "(":
		return syntax.TsParen
	case "-e", "-a":
		return syntax.TsExists
	case "-f":
		return syntax.TsRegFile
	case "-d":
		return syntax.TsDirect
	case "-c":
		return syntax.TsCharSp
	case "-b":
		return syntax.TsBlckSp
	case "-p":
		return syntax.TsNmPipe
	case "-S":
		return syntax.TsSocket
	case "-L", "-h":
		return syntax.TsSmbLink
	case "-k":
		return syntax.TsSticky
	case "-g":
		return syntax.TsGIDSet
	case "-u":
		return syntax.TsUIDSet
	case "-G":
		return syntax.TsGrpOwn
	case "-O":
		return syntax.TsUsrOwn
	case "-r":
		return syntax.TsRead
	case "-w":
		return syntax.TsWrite
	case "-x":
		return syntax.TsExec
	case "-s":
		return syntax.TsNoEmpty
	case "-t":
		return syntax.TsFdTerm
	case "-z":
		return syntax.TsEmpStr
	case "-n":
		return syntax.TsNempStr
	default:
		return illegalTok
	}
}

// testBinaryOp is like syntax's, but with -a and -o, and without =~ or ==:
// dash's test has no ==, so `[ x == x ]` is "[: x: unexpected operator",
// status 2 (bssh used to accept it as bash does, status 0).
func testBinaryOp(val string) syntax.BinTestOperator {
	switch val {
	case "-a":
		return syntax.AndTest
	case "-o":
		return syntax.OrTest
	case "=":
		return syntax.TsMatch
	case "!=":
		return syntax.TsNoMatch
	case "-nt":
		return syntax.TsNewer
	case "-ot":
		return syntax.TsOlder
	case "-ef":
		return syntax.TsDevIno
	case "-eq":
		return syntax.TsEql
	case "-ne":
		return syntax.TsNeq
	case "-le":
		return syntax.TsLeq
	case "-ge":
		return syntax.TsGeq
	case "-lt":
		return syntax.TsLss
	case "-gt":
		return syntax.TsGtr
	// POSIX gives [ and test the string comparisons < and > (escaping the
	// redirection operators: [ a \< b ]); dash implements them here.
	case "<":
		return syntax.TsBefore
	case ">":
		return syntax.TsAfter
	default:
		return illegalTok
	}
}
