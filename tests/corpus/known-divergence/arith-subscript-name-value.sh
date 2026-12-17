#!/bin/sh
# A name read before an arithmetic parse error inside one statement: dash
# converts the name's value (its assignment already ran, earlier in the same
# line) and reports `Illegal number`, while bssh reports the parse error.
# Found by breaker 2026-12-17 (dash 0.5.12, bssh 1b05b61); re-measured
# 2026-12-17 at 61113e3.
#
#   x=abc; echo $(( x[1] ))
#     dash: Illegal number: abc                                  (2)
#     bssh: arithmetic expression: expecting EOF: " x[1] "       (2)
#
# With the assignment on its own line bssh matches dash for `x[1]`:
#   x=abc
#   echo $(( x[1] ))     dash and bssh: c.sh: 2: Illegal number: abc
# so it is the same-line case that differs: a script runs line by line, and
# within one line the partial-expression name conversion does not see the
# assignment.
#
# A quoted name is a different gap, not this one (re-measured at HEAD
# 0cf3d63, dash 0.5.12), with the assignment on the line before:
#   x=abc
#   echo $(( x"1" ))          dash Illegal number: abc; bssh expecting EOF
#   echo $(( x'1' ))          the same
#   echo $(( 1 + x"1" ))      the same
# while `x=abc` then `echo $(( 1 + x[1] ))` matches, and so do
# `echo $(( (x)"1" ))` and `echo $(( x[1]"2" ))` (a subscript or a paren
# read a value first). x=5 then `echo $(( x"1" ))` is expecting EOF in both:
# a numeric value is not Illegal number. dash's lexer ends the name at the
# quote and converts it; bssh reads the whole word first, so it never gets
# to the name. In an untaken arm dash only parses: `x=abc; echo $(( 0 && x"1" ))`
# is expecting EOF in both.
#
# Measured one probe at a time; each line exits 2, so the file keeps them in
# comments and the last one runs.
#   x=abc; echo $(( x[1] ))        dash Illegal number: abc
#   x=abc; echo $(( x 1 ))         dash Illegal number: abc
#   x=abc; echo $(( x[1] + 1 ))    dash Illegal number: abc
#   x=abc; echo $(( (x[1]) ))      dash Illegal number: abc
#   x=abc; echo $(( 1 + x[1] ))    dash Illegal number: abc
#   x=abc; echo $(( x[1]=2 ))      dash Illegal number: abc
#   x=abc; echo $(( x[1]++ ))      dash Illegal number: abc
#   x=abc; echo $(( x"1" ))        dash Illegal number: abc
#   x=abc; echo $(( 0||x[1] ))     dash Illegal number: abc
#   x=abc; echo $(( -x[1] ))       dash Illegal number: abc
#   x=abc; echo $(( !x[1] ))       dash Illegal number: abc
#   x="abc 1"; echo $(( x[1] ))    dash Illegal number: abc 1
#   x=abc; echo $(( 0 && x[1] ))   both expecting EOF (the untaken arm is parsed)
#   x=abc; echo $(( 1?2:x[1] ))    both expecting EOF
#   x=5;   echo $(( x[1] ))        both expecting EOF: " x[1] "
#   unset x; echo $(( x[1] ))      both expecting EOF: " x[1] "
#   x=abc; echo $(( x?1:2 ))       both Illegal number: abc
#
# bssh ends the whole script at the first arithmetic parse error, so only the
# first line is seen under it.
#
#   dash arith-subscript-name-value.sh
#   bssh net arith-subscript-name-value.sh
x=abc; echo $(( x[1] ))
