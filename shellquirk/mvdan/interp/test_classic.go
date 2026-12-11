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

func (p *testParser) classicTest(fval string, pastAndOr bool) syntax.TestExpr {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxTestNesting {
		p.errf("nesting is deeper than %d levels", maxTestNesting)
		// Stop parsing, ignoring any further errors caused by doing so.
		p.eof, p.val, p.rem = true, "", nil
		p.err = func(error) {}
		return nil
	}
	var left syntax.TestExpr
	if pastAndOr {
		left = p.testExprBase(fval)
	} else {
		left = p.classicTest(fval, true)
	}
	if left == nil || p.eof || p.val == ")" {
		return left
	}
	opStr := p.val
	op := testBinaryOp(p.val)
	if op == illegalTok {
		// sh names the left operand it already read, not this word:
		// [ a b c ] is "[: a: unexpected operator".
		if p.last != "" {
			p.errf("%s: unexpected operator", p.last)
		} else {
			p.errf("%s: unexpected operator", p.val)
		}
		p.eof, p.val, p.rem = true, "", nil
		return nil
	}
	// With four arguments or more, sh only accepts -a and -o after an
	// operand which is a single word: [ -e a = b ] is "[: a: unexpected
	// operator", status 2, not a test of -e a. On anything else the word
	// after the left operand is the one sh complains about.
	if op != syntax.AndTest && op != syntax.OrTest {
		switch left := left.(type) {
		case *syntax.Word:
		case *syntax.UnaryTest:
			if word, ok := left.X.(*syntax.Word); ok {
				p.errf("%s: unexpected operator", word.Parts[0].(*syntax.SglQuoted).Value)
			}
			p.eof, p.val, p.rem = true, "", nil
			return nil
		default:
			// The left operand is a comparison; sh stops at it and names
			// the last word it read.
			p.leftover()
			return nil
		}
	}
	b := &syntax.BinaryTest{
		Op: op,
		X:  left,
	}
	p.next()
	switch b.Op {
	case syntax.AndTest, syntax.OrTest:
		// A missing right operand is already an error: sh reports one
		// message, not that and "-a must be followed by an expression".
		if b.Y = p.classicTest(opStr, false); b.Y == nil && !p.eof {
			p.errf("%s must be followed by an expression", opStr)
		}
	default:
		b.Y = p.followWord(opStr)
	}
	return b
}

func (p *testParser) testExprBase(fval string) syntax.TestExpr {
	if p.eof || p.val == ")" {
		return nil
	}
	op := testUnaryOp(p.val)
	switch op {
	case syntax.TsNot:
		u := &syntax.UnaryTest{Op: op}
		p.next()
		u.X = p.classicTest(op.String(), false)
		return u
	case syntax.TsParen:
		pe := &syntax.ParenTest{}
		p.next()
		pe.X = p.classicTest(op.String(), false)
		if p.val != ")" {
			p.errf("reached %s without matching '(' with ')'", p.val)
		}
		p.next()
		return pe
	case illegalTok:
		return p.followWord(fval)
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

// testBinaryOp is like syntax's, but with -a and -o, and without =~.
func testBinaryOp(val string) syntax.BinTestOperator {
	switch val {
	case "-a":
		return syntax.AndTest
	case "-o":
		return syntax.OrTest
	case "==", "=":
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
