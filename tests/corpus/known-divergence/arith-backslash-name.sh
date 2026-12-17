#!/bin/sh
# A name followed by an escaped character in arithmetic: dash's lexer ends
# the name at the backslash and converts the name's value, then reads the
# escaped character as the next token; bssh's lexer keeps the escaped byte in
# the word, so `x\1` is the literal `x1`. Found by breaker 2026-12-17
# (dash 0.5.12, bssh 835f17c).
#
#   x=abc; echo $(( x\1 ))
#     dash: Illegal number: abc                                (2)
#     bssh: 0                                                  (0)
#
# Measured one probe at a time:
#   x=abc; echo $(( x\1 ))    dash Illegal number: abc,  bssh 0
#   x=abc; echo $(( x\y ))    dash Illegal number: abc,  bssh 0
#   x=5;   echo $(( x\1 ))    dash expecting EOF: " x\1 ",  bssh 0
#   echo $(( 5\1 ))          dash expecting EOF: " 5\1 ",  bssh 51
#   x=abc; echo $(( x\ 1 ))   both Illegal number: abc (a space after the
#                            backslash; bssh exits 2 here)
#
# Each line exits 2 under dash, so each runs in its own subshell; the first
# difference under bssh is the first line.
#
#   dash arith-backslash-name.sh
#   bssh net arith-backslash-name.sh
x=abc
( echo $(( x\1 )) )
( echo $(( x\y )) )
x=5
( echo $(( x\1 )) )
( echo $(( 5\1 )) )
