#!/bin/sh
# Wording of a parse error, bssh against dash: several constructs dash names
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
# Still differing constructs, bssh against dash 0.5.12 (measured 2026-12-14
# at f3cb1e3, one-machine alpha.net, prefix left off):
# echo ${a     not a valid parameter expansion operator: "\n"  vs  Missing '}'
# echo ${      end of file unexpected (expecting "}")          vs  Missing '}'
# echo `a      reached EOF without closing quote "`"           vs  EOF in backquote substitution
# echo "a      reached EOF without closing quote `"`           vs  Unterminated quoted string
# ((1+         `+` must be followed by an expression           vs  end of file unexpected (expecting ")")
# ((1+2)       reached `)` without matching `((` with `))`     vs  end of file unexpected (expecting ")")
# ;            `;` can only immediately follow a statement    vs  ";" unexpected
# &            `&` can only immediately follow a statement    vs  "&" unexpected
# ;;           `;;` can only be used in a case clause         vs  ";;" unexpected
# &&           `&&` can only immediately follow a statement   vs  "&&" unexpected
# case a in b| newline unexpected (expecting ")")              vs  end of file unexpected (expecting ")")
# ( ;          `(` must be followed by a statement list       vs  ";" unexpected
# { ;          `{` must be followed by a statement list       vs  ";" unexpected
# ( }          "}" unexpected (expecting ")")                 vs  "}" unexpected
# if }         "}" unexpected (expecting "then")              vs  "}" unexpected
#
# Now matching: `(` (empty subshell), `( `, `( # c`, `a | (`, `! (`,
# `case a in b) (`, `( a`, `( )`, `{ a`, `echo $(`, `echo $((1+` (the prefix
# apart), and `case a in b|` with no trailing newline.
# The loop prints dash's line for each construct; to see bssh's, run
# `bssh net FILE` by hand (the table above is the recorded pair).
for c in 'echo ${a' 'echo ${' 'echo `a' 'echo "a' '((1+' '((1+2)' ';' '&' ';;' '&&' 'case a in b|' '( ;' '{ ;' '( }' 'if }'; do
  printf '%s\n' "$c" > /tmp/unclosed-wording.sh.$$
  dash /tmp/unclosed-wording.sh.$$ 2>&1 | sed -E 's/^[^ ]*: ?[0-9]+(:[0-9]+)?: //'
  echo "  <- [$c]"
done
rm -f /tmp/unclosed-wording.sh.$$
