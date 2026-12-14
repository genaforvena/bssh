#!/bin/sh
# Arithmetic errors where bssh and dash disagree, re-measured 2026-12-14 at
# HEAD 15e62ee with dash 0.5.12:
#
#   $(( 1.5 ))     dash: expecting EOF: " 1.5 "
#                  bssh: bssh:1:11: floating point arithmetic is a zsh feature
#   $(( f(1) ))    dash: expecting EOF: " f(1) "
#                  bssh: math function calls are a zsh feature
#   $(( (1 , 2) )) dash: expecting ')': " (1 , 2) ", exit 2
#                  bssh: prints 2, exit 0 -- it evaluates the comma
#   $(( x = 3, x + 1 )) dash: expecting EOF: " x = 3, x + 1 ", exit 2
#                  bssh: prints 4 and sets x=3 -- the comma has a side effect
#
# A comma expression dash rejects is evaluated by bssh.

# Each line exits 2 under dash, so only the first runs: run them one at a
# time to compare.
echo $(( 1.5 )); echo "float rc=$?"
echo $(( f(1) )); echo "call rc=$?"
echo $(( (1 , 2) )); echo "paren-comma rc=$?"
