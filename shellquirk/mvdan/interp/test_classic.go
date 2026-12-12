// Copyright (c) 2017, Daniel Martí <mvdan@mvdan.cc>
// See LICENSE for licensing information

package interp

import (
	"fmt"

	"mvdan.cc/sh/v3/syntax"
)

const illegalTok = 0

// maxTestNesting is how deeply test expressions may be nested,
// such as via many "!" or "-a" arguments,
// so that a long list of arguments cannot overflow the Go stack.
const maxTestNesting = 10_000

type testParser struct {
	eof bool
	val string
	rem []string
	// last is the last word the expression consumed; sh names it when
	// words are left over: "[ a = b = c ]" complains about "b".
	last string

	depth int

	err func(err error)
}

func (p *testParser) errf(format string, a ...any) {
	p.err(fmt.Errorf(format, a...))
}

// stopped ends parsing after an error, so no later word is reported too.
func (p *testParser) stopped() {
	p.eof, p.val, p.rem = true, "", nil
}

func (p *testParser) next() {
	if p.eof || len(p.rem) == 0 {
		p.eof = true
		p.val = ""
		return
	}
	p.val = p.rem[0]
	p.rem = p.rem[1:]
}

// followWord reads the right operand of a binary operator. A missing one
// is sh's "[: OP: argument expected" (dash: "[ a = ]" names "="), not
// "must be followed by a word".
func (p *testParser) followWord(fval string) *syntax.Word {
	if p.eof {
		p.errf("%s: argument expected", fval)
		p.stopped()
		return expandedWord("")
	}
	p.last = p.val
	w := expandedWord(p.val)
	p.next()
	return w
}

// leftover reports the words the expression did not consume, as sh does:
// "[ a = b = c ]" names "b", the last word it read, not the one after it.
func (p *testParser) leftover() {
	if p.eof {
		return
	}
	p.errf("%s: unexpected operator", p.last)
	p.eof, p.val, p.rem = true, "", nil
}

// expandedWord returns a word for an argument which was already expanded,
// so that expanding it again keeps it as-is, including any backslashes.
func expandedWord(s string) *syntax.Word {
	return &syntax.Word{Parts: []syntax.WordPart{&syntax.SglQuoted{Value: s}}}
}

// classicTest parses a whole [ expression and reports any word left over,
// as sh evaluates one: ! applies to a single primary, and -a and -o have
// equal precedence, grouping left to right. bssh used to let ! extend over
// a following -a/-o expression and made -a swallow a later -o, so
// [ ! a = b -o c = c ] was 1 instead of sh's 0.
func (p *testParser) classicTest(fval string) syntax.TestExpr {
	expr := p.testExpr(fval, 0)
	p.leftover()
	return expr
}

// testExpr parses primaries joined by -a or -o, -a binding tighter as in
// sh's grammar: [ x -o y -a "" ] is x -o (y -a "").
func (p *testParser) testExpr(fval string, minPrec int) syntax.TestExpr {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxTestNesting {
		p.errf("nesting is deeper than %d levels", maxTestNesting)
		// Stop parsing, ignoring any further errors caused by doing so.
		p.eof, p.val, p.rem = true, "", nil
		p.err = func(error) {}
		return nil
	}
	left := p.testNot(fval)
	for left != nil && !p.eof {
		op := testBinaryOp(p.val)
		prec := 0
		switch op {
		case syntax.AndTest:
			prec = 2
		case syntax.OrTest:
			prec = 1
		}
		if prec == 0 || prec < minPrec {
			break
		}
		opStr := p.val
		p.next()
		// A missing right operand is already an error: sh reports one
		// message, not that and "-a must be followed by an expression".
		right := p.testExpr(opStr, prec+1)
		if right == nil && !p.eof {
			p.errf("%s must be followed by an expression", opStr)
		}
		left = &syntax.BinaryTest{Op: op, X: left, Y: right}
	}
	return left
}

// testNot parses ! and the primary it negates, as sh does: a chain of !
// applies to one primary, never to a following -a/-o expression.
func (p *testParser) testNot(fval string) syntax.TestExpr {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxTestNesting {
		p.errf("nesting is deeper than %d levels", maxTestNesting)
		p.eof, p.val, p.rem = true, "", nil
		p.err = func(error) {}
		return nil
	}
	if p.eof || p.val == ")" {
		return nil
	}
	if p.val == "!" {
		p.next()
		return &syntax.UnaryTest{Op: syntax.TsNot, X: p.testNot("!")}
	}
	return p.testPrimary(fval)
}

// testPrimary parses one operand, or a word compared with a binary
// operator: [ a = b ] is one primary, so ! negates the whole comparison.
func (p *testParser) testPrimary(fval string) syntax.TestExpr {
	if p.eof || p.val == ")" {
		return nil
	}
	op := testUnaryOp(p.val)
	switch op {
	case syntax.TsParen:
		pe := &syntax.ParenTest{}
		p.next()
		pe.X = p.testExpr(op.String(), 0)
		if p.val != ")" {
			p.errf("reached %s without matching '(' with ')'", p.val)
		}
		p.next()
		return pe
	case illegalTok:
		left := p.followWord(fval)
		if p.eof || p.val == ")" || p.val == "-a" || p.val == "-o" {
			return left
		}
		// A word followed by a binary operator compares the two.
		opStr := p.val
		op := testBinaryOp(opStr)
		if op == illegalTok {
			return left
		}
		p.next()
		return &syntax.BinaryTest{Op: op, X: left, Y: p.followWord(opStr)}
	default:
		u := &syntax.UnaryTest{Op: op}
		p.next()
		if p.eof {
			// make [ -e ] fall back to [ -n -e ], i.e. use
			// the operator as an argument
			return expandedWord(op.String())
		}
		u.X = p.followWord(op.String())
		return u
	}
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
