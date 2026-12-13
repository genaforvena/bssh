#!/bin/sh
# Arithmetic errors where bssh and dash disagree, re-measured 2026-12-13 at
# HEAD a2d6694 with dash 0.5.12:
#
#   $(( x[1] + ))  dash: expecting EOF: " x[1] +  "
#                  bssh: expecting primary: " x[1] +  "
#   $(( 1 , ))     dash: expecting EOF: " 1 ,  "
#                  bssh: expecting primary: " 1 ,  "
#   $(( 1.5 ))     dash: expecting EOF: " 1.5 "
#                  bssh: bssh:1:11: floating point arithmetic is a zsh feature
#   $(( f(1) ))    dash: expecting EOF: " f(1) "
#                  bssh: math function calls are a zsh feature
#   $(( (1 , 2) )) dash: expecting ')': " (1 , 2) ", exit 2
#                  bssh: prints 2, exit 0 -- it evaluates the comma
#   $(( x = 3, x + 1 )) dash: expecting EOF: " x = 3, x + 1 ", exit 2
#                  bssh: prints 4 and sets x=3 -- the comma has a side effect
#
# The first two show a parse error inside parentheses keeps bssh's own
# wording where dash wants EOF, and a comma expression dash rejects is
# evaluated by bssh. `(1 + )` matched dash at the 2026-12-13 re-measurement.
#
# Each line exits 2 under dash, so only the first runs: run them one at a
# time to compare.
echo $(( x[1] + )); echo "x[1]+ rc=$?"
echo $(( 1 , )); echo "comma rc=$?"
echo $(( 1.5 )); echo "float rc=$?"
echo $(( f(1) )); echo "call rc=$?"
echo $(( (1 , 2) )); echo "paren-comma rc=$?"
