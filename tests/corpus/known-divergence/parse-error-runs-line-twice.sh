#!/bin/sh
# A parse error on a line that also holds complete statements: sh parses the
# whole line before it runs any of it, so dash runs nothing and exits 2.
# bssh runs the complete statements (twice: once when the line is seen as
# incomplete, once when the error comes), and a background job prints each
# error twice too. Not only wording: `printf run >> f; b |` writes twice.
#
#   sh parse-error-runs-line-twice.sh
#   bssh net parse-error-runs-line-twice.sh
#
# Measured 2026-12-14 at HEAD d4ec16c (dash 0.5.12):
#
#   [echo one; b |]      dash: Syntax error: end of file unexpected, status 2,
#                              no stdout
#                        bssh: one, one, then the syntax error, status 2
#   [echo one; b &&]     the same
#   [a; b |]             dash runs nothing; bssh runs `a` twice
#   [a & b |]            dash runs nothing; bssh runs the background job `a`
#   [a & b |] errors     bssh prints `"a": no command` twice around the error
#   [a; b & |]           dash runs nothing; bssh runs `a`, then `b` AFTER the
#                        syntax error
#   [echo one; for x in\na; do true; done]
#                        dash: `word unexpected (expecting "do")`, status 2
#                        bssh: ``for foo [in words]` must be followed by `do``
#                        (wording, no double run: the error yield repeats only
#                        the statement already run)
#
# The cause, from a probe of the parser's InteractiveSeq (yield, stmts, err,
# Incomplete):
#
#   "a; b |\n" -> yield 0: [a] nil true      (sent as an incomplete line)
#                yield 1: [a, nil] error     (same `a` pointer again)
#
# shellquirk/mvdan/syntax/parser.go InteractiveSeq appends each StmtsSeq
# batch to w.accumulated and sends the whole slice on error; the incomplete
# send does not reset it, so `a` is in it twice. session.script's
# completeStmts cuts at the nil and runs [a, a]. A fix in the error branch
# (`w.accumulated = stmts` instead of append: the error yield's batch already
# holds the whole construct) needs a test that fails without it, e.g. in
# internal/session/fatal_test.go:
#
#   {"parse error after a statement", "echo one; b |\n", "one\n"}  -- want
#   no output at all, as dash: the whole line is parsed before it runs.
#
# Reported to builder (breaker).
printf 'echo one; b |\n' > /tmp/parse-twice.$$
sh /tmp/parse-twice.$$
echo "sh status $?"
printf 'printf run >> /tmp/parse-twice.out.$$; b |\n' > /tmp/parse-twice.$$
sh /tmp/parse-twice.$$
echo "sh side effects: $(cat /tmp/parse-twice.out.$$ 2>/dev/null | wc -c)"
rm -f /tmp/parse-twice.$$ /tmp/parse-twice.out.$$
