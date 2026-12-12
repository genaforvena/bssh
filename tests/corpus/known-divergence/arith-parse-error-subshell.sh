#!/bin/sh
# A parse error in $(( )) inside a subshell, a background job or a pipeline
# is fatal in bssh but not in dash, found by breaker 2026-12-12 on 045c85d
# (dash 0.5.12) and re-measured at HEAD 585ca9c.
#
#   dash: arithmetic expression: expecting primary: "1+"   st=2, `after` runs
#   bssh: bssh:1:12: `+` must be followed by an expression   st=2, no `after`
#
# The same holds for the float literal `1.5`, which bssh words as
# "floating point arithmetic is a zsh feature". A runtime error, `1/0`, is
# not fatal in either shell (`st=2 after`), so the difference is the parse
# error only. dash parses and runs one command unit at a time, so a unit
# that is a pipeline, a background job, a brace group piped, an assignment
# or a subshell recovers and the next line runs; bssh parses the whole
# script first and stops at the first one. At top level, and for a plain
# redirection, dash is fatal too, so both agree there.
( echo $((1+)) )
echo st=$? after
( echo $((1.5)) )
echo st=$? after
( echo $((1/0)) )
echo st=$? after
# Each of these stops bssh at the first unit; dash prints the error and
# runs the rest of the lines.
echo $(( 1 + )) | cat; echo "pipe st=$?"
echo $(( 1 + )) & wait; echo "bg st=$?"
x=$( echo $(( 1 + )) ); echo "assign st=$? x=[$x]"
{ echo $(( 1 + )); } | cat; echo "brace-pipe st=$?"
