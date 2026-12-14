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
# Measured 2026-12-14 at HEAD 8ca3d28, one-machine alpha.net, dash 0.5.12,
# prefix left off. These still differ:
#
#   [echo ${a]     dash: Syntax error: Missing '}'
#                  bssh: not a valid parameter expansion operator: "\n"
#   [echo ${]      dash: Syntax error: Missing '}'
#                  bssh: Syntax error: end of file unexpected (expecting "}")
#   [echo `a]      dash: Syntax error: EOF in backquote substitution
#                  bssh: reached EOF without closing quote "`"
#   [echo "a]      dash: Syntax error: Unterminated quoted string
#                  bssh: reached EOF without closing quote `"`
#   [echo 'a]      dash: Syntax error: Unterminated quoted string
#                  bssh: reached EOF without closing quote `'`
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
#
# These now match, after efc76fc, 5baf61f, f3cb1e3 and 2d851cd: a lone
# `;` `&` `;;` `&&` `||` `|` `|&` `;&`, `( ;`, `{ ;`, `(` (empty subshell),
# `( `, `( # c`, `a | (`, `! (`, `case a in b) (`, `( a`, `( )`, `{ a`,
# `echo $(`, `echo $((1+`.
# The loop prints dash's line for each construct; to see bssh's, run
# `bssh net FILE` by hand and compare.
for c in 'echo ${a' 'echo ${' 'echo `a' 'echo "a' "echo 'a" '((1+' '((1+2)' ';' '&' ';;' '&&' '||' '|' '|&' ';&' 'case a in b|' '( ;' '{ ;' '( }' 'if }' '(' '( ' '( # c' 'a | (' '! (' 'case a in b) (' '( a' '( )' '{ a' 'echo $(' 'echo $((1+'; do
  printf '%s\n' "$c" > /tmp/unclosed-wording.sh.$$
  dash /tmp/unclosed-wording.sh.$$ 2>&1 | sed -E 's/^[^ ]*: ?[0-9]+(:[0-9]+)?: //'
  echo "  <- [$c]"
done
rm -f /tmp/unclosed-wording.sh.$$
