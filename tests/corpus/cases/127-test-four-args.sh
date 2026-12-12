#!/bin/sh
# Four-argument [ and test with an operator other than -a, -o, ! or ( are
# errors in sh: "[: ARG: unexpected operator", status 2, where ARG is the
# last word the expression read: b for [ a = b = c ], a for [ a b c ].
# bssh panicked on [ a = b = c ] (bashTest asserted a *syntax.Word) and
# named the word after that one. Covered by TestTestFourArgs in
# internal/session/exec_test.go.
# -a and -o keep their operands, and a negation is tested on its own: the
# status of a negation inside -o differs (sh 0, bssh 1, see the wall).
[ a = b = c ]
echo "four-args exit $?"
[ -e a = b ]
echo "unary-binary exit $?"
[ a \< b = c ]
echo "angle exit $?"
[ a = b x ]
echo "eq-extra exit $?"
test a = b = c
echo "test exit $?"
[ a -a b = c ]
echo "and exit $?"
[ a -o b = c ]
echo "or exit $?"
# A [ with no closing ] still reads its words: sh says what was wrong with
# them first ("[: a: unexpected operator") and only then "[: missing ]".
[ -v = b
echo "unary-no-close exit $?"
[ ! a b
echo "not-extra exit $?"
[ -e a b
echo "unary-extra exit $?"
