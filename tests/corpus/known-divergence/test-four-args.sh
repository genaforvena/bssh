# [ with four arguments whose operator is not "!" or "(" is an error in sh:
# "[: b: unexpected operator", exit 2. bssh panics instead, in bashTest: the
# classic parser builds a BinaryTest whose operand is not always a word
# ([ a = b = c ], [ -e a = b ]), and the "=" case asserts *syntax.Word.
[ a = b = c ]
echo "four-args exit $?"
[ -e a = b ]
echo "unary-binary exit $?"
[ a \< b = c ]
echo "angle exit $?"
