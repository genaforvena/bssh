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
# No construct in this corpus still differs, bssh against dash 0.5.12
# (measured 2026-12-14 at 2d851cd, one-machine alpha.net, prefix left off).
# Earlier entries here -- `echo ${a`, `echo ${`, backquote and quote at EOF,
# `((1+`, `((1+2)`, a lone `;` `&` `;;` `&&`, `case a in b|`, `( ;`, `{ ;`,
# `( }`, `if }` -- now match, after efc76fc, 5baf61f, f3cb1e3 and 2d851cd.
# Also matching: `(` (empty subshell), `( `, `( # c`, `a | (`, `! (`,
# `case a in b) (`, `( a`, `( )`, `{ a`, `echo $(`, `echo $((1+`.
# The loop prints dash's line for each construct; to see bssh's, run
# `bssh net FILE` by hand and compare.
for c in 'echo ${a' 'echo ${' 'echo `a' 'echo "a' '((1+' '((1+2)' ';' '&' ';;' '&&' '||' '|' '|&' ';&' 'case a in b|' '( ;' '{ ;' '( }' 'if }'; do
  printf '%s\n' "$c" > /tmp/unclosed-wording.sh.$$
  dash /tmp/unclosed-wording.sh.$$ 2>&1 | sed -E 's/^[^ ]*: ?[0-9]+(:[0-9]+)?: //'
  echo "  <- [$c]"
done
rm -f /tmp/unclosed-wording.sh.$$
