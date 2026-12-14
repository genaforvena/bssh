#!/bin/sh
# A syntax error in a branch dash would not evaluate: dash parses the whole
# arithmetic expression before it evaluates any of it, so junk in the
# untaken side of `&&`, `||` or `?:` is still an error (exit 2). bssh
# short-circuits first and never parses that side, so it prints a value and
# exits 0. A runtime error there (`1/0`) is not an error in either shell,
# which is why this is about the parse, not about laziness itself.
#
#   $(( 0 && @ ))        dash and bssh: arithmetic expression: expecting primary: " 0 && @ "  (2)
#   $(( 1 || @ ))        dash and bssh: expecting primary  (2)
#   $(( 0 ? @ : 2 ))     dash: expecting primary  (2)   bssh: 2 (0)
#   $(( 1 ? 1 : x[1] ))  dash: expecting EOF: " 1 ? 1 : x[1] "  (2)  bssh: 1 (0)
#   $(( 1 ? 1 : 1/0 ))   both: 1 (0), the untaken side is not evaluated
#
# Measured 2026-12-14 (dash 0.5.12, HEAD 4af00b1), for the parse-only pass
# the fix needs: dash still EXPANDS words in a skipped arm, so
# `$(( 0 && $(echo @) ))` is an error (" 0 && @") and `0 && ${x:=5}`
# assigns x; but it does not evaluate the expanded expression there:
# `0 && 1/0`, `0 && 1%0`, `0 && 1 << 100` and `0 && 9223372036854775808`
# are all 0. A variable's value is not expanded into an expression when
# skipped: `y=1+2; $(( 0 && y ))` is 0, and so is `$(( 0 && $y ))`; with y
# unset the second one is "expecting primary" (the expansion is empty).
# Assignments and subscripts in a skipped arm still fail when their grammar
# is wrong (`0 && x+=1` is EOF), and a subscript leaves dash's est() at its
# level (`0 && (a[1])` is "expecting ')'", `0 && a[1]` is EOF), as everywhere
# else. A parenthesised assignment parses: `0 && (x+=1)` is 0.
#
# Re-measured 2026-12-14 at d220598 (dash 0.5.12, one-machine `home`
# network, bssh built from HEAD): bssh still short-circuits where dash
# parses the skipped arm -- `0 && (x+=1)`, `0 && (a[1])`, `0 && a[1]` and
# `0 && $z` with z unset are 0 in bssh, while dash gives 0,
# "expecting ')'", "expecting EOF" and "expecting primary" (an unset
# variable expands to nothing). What both agree on: `0 && x+=1` is EOF, and
# `$(echo @)` is expanded by both before the error; bssh names the
# unexpanded text in its message (" 0 && $(echo @) ").
#
# Found by breaker 2026-12-13 at HEAD 00f9db1 (dash 0.5.12). Each line is a
# separate expansion; the first dash error ends the script, so run them one
# at a time to compare.
#
#   sh arith-lazy-branch.sh
#   bssh net arith-lazy-branch.sh
echo $(( 0 && @ ))
echo $(( 1 || @ ))
echo $(( 0 ? @ : 2 ))
echo $(( 1 ? 1 : x[1] ))
echo $(( 1 ? 1 : 1/0 ))
