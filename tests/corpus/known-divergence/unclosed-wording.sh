#!/bin/sh
# Wording of a parse error, bssh against dash: some constructs dash names
# one way and bssh another. Both exit 2 with nothing on stdout, so only the
# stderr text differs (run.sh does not compare stderr, which is why these are
# here and not in cases/).
#
#   sh unclosed-wording.sh
#   bssh net unclosed-wording.sh
#
# Each line runs in a subshell so the first fatal error does not hide the rest.
# The bssh and dash lines below are what each prints (file and line:col
# prefixes left off; bssh's prefix is a separate, general format).
#
# Measured 2026-12-14 at HEAD 0da4361, one-machine home, dash 0.5.12,
# prefix left off. These still differ:
#
#   [echo ${a]     dash: Syntax error: Missing '}'
#                  bssh: not a valid parameter expansion operator: "\n"
#   [echo ${]      dash: Syntax error: Missing '}'
#                  bssh: Syntax error: end of file unexpected (expecting "}")
#   [((1+]         dash: Syntax error: end of file unexpected (expecting ")")
#                  bssh: `+` must be followed by an expression
#   [((1+2)]       dash: Syntax error: end of file unexpected (expecting ")")
#                  bssh: reached `)` without matching `((` with `))`
#   [case a in b|] dash: Syntax error: end of file unexpected (expecting ")")
#                  bssh: Syntax error: newline unexpected (expecting ")")
#   [( }]          dash: Syntax error: "}" unexpected
#                  bssh: Syntax error: "}" unexpected (expecting ")")
#   [if }]         dash: Syntax error: "}" unexpected
#                  bssh: Syntax error: "}" unexpected (expecting "then")
#   [echo `"x]    dash: Syntax error: EOF in backquote substitution
#                  bssh: Syntax error: Unterminated quoted string
#   [echo `"`a]   dash: Syntax error: Unterminated quoted string
#                  bssh: reached "`" without closing quote `"`
#
# The same families, measured the same way (not all in the loop below):
# every unclosed ${ at EOF is dash's `Syntax error: Missing '}'`; bssh says
# `not a valid parameter expansion operator: "\n"` for `${a`, `${!a`,
# `${a:-x`, `end of file unexpected (expecting "}")` for `${`, `${a:-`,
# `${a:1`, `${a^`, `cannot combine multiple parameter expansion operators`
# for `${#a`, and `` `[` must be followed by an expression `` for `${a[`.
# `((1`, `((1)`, `(( )`: dash `end of file unexpected (expecting ")")` or
# `")" unexpected`, bssh `(expecting "))")`, `reached `)` without matching
# `((` with `))`, `` `((` must be followed by an expression ``. A keyword
# where an opener wants its closer, `( fi`, `{ fi`, `if fi`, `while }`, is
# `"X" unexpected` in dash and `"X" unexpected (expecting ...)` in bssh.
# `for )`: dash `Bad for loop variable`, bssh `` `for` must be followed by a
# literal ``. `a & b |`: dash reports the parse error and runs nothing; bssh
# runs `a` and prints its error around the syntax error.
#
# These now match, after efc76fc, 5baf61f, f3cb1e3, 2d851cd, d4ec16c and
# 0da4361: a lone `;` `&` `;;` `&&` `||` `|` `|&` `;&`, `( ;`, `{ ;`, `(` (empty
# subshell), `( `, `( # c`, `a | (`, `! (`, `case a in b) (`, `( a`, `( )`,
# `{ a`, `echo $(`, `echo $((1+`, an unclosed quote at EOF (`echo "a`,
# `echo 'a` are `Unterminated quoted string`, `echo `a` and a backquote
# inside "..." or ${...} are `EOF in backquote substitution`), and a quote
# opened inside a backquote at EOF (`echo `"a`, `echo `'a` are `EOF in
# backquote substitution`, not the inner quote's wording).
# The loop prints dash's line for each construct; to see bssh's, run
# `bssh net FILE` by hand and compare.
for c in 'echo ${a' 'echo ${' 'echo `a' 'echo "a' "echo 'a" '((1+' '((1+2)' ';' '&' ';;' '&&' '||' '|' '|&' ';&' 'case a in b|' '( ;' '{ ;' '( }' 'if }' '(' '( ' '( # c' 'a | (' '! (' 'case a in b) (' '( a' '( )' '{ a' 'echo $(' 'echo $((1+'; do
  printf '%s\n' "$c" > /tmp/unclosed-wording.sh.$$
  dash /tmp/unclosed-wording.sh.$$ 2>&1 | sed -E 's/^[^ ]*: ?[0-9]+(:[0-9]+)?: //'
  echo "  <- [$c]"
done
rm -f /tmp/unclosed-wording.sh.$$
