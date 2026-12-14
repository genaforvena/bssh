#!/bin/sh
# Arithmetic errors the evaluator words after a comma or subscript read a
# value, measured 2026-12-14 at HEAD 67f5a24 with dash 0.5.12:
#
#   $(( 1 , @ ))       dash: expecting EOF: " 1 , @ "
#                      bssh: expecting primary: " 1 , @ "
#   $(( (1 , @) ))     dash: expecting ')': " (1 , @) "
#                      bssh: expecting primary: " (1 , @) "
#   $(( x[1] + @ ))    dash: expecting EOF: " x[1] + @ "
#                      bssh: expecting primary: " x[1] + @ "
#   $(( (1 , 2) + @ )) dash: expecting ')': " (1 , 2) + @ "
#                      bssh: expecting primary: " (1 , 2) + @ "
#
# dash's est() stays at the parenthesis level of the last value a comma or
# subscript read, so an error after it names that level's expectation; bssh
# parses these fine and the evaluator (shellquirk/mvdan/expand/arith.go)
# words a token that starts no primary as `expecting primary`. The parse-error
# wording side is fixed (commits b130e75, 67f5a24).
#
# Each exits 2 under dash, so run them one at a time.
echo $(( 1 , @ ))
echo $(( (1 , @) ))
echo $(( x[1] + @ ))
echo $(( (1 , 2) + @ ))
