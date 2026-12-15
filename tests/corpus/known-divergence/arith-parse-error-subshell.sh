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
# error only. At top level, and for a plain redirection, dash is fatal too,
# so both agree there.
#
# The rule, measured with dash 0.5.12 on 2026-12-15: dash parses and runs one
# command unit at a time, and the unit is the and-or list up to `;` or a
# newline. A CHILD context inside the unit -- a subshell, a pipeline element,
# a background job, a command substitution -- parses and runs in a child:
# a parse error there ends the child (status 2) and the parent goes on.
# Everywhere else -- top level, an if/while/for/case condition or body, a
# function body, a brace group on its own, a redirection, `a && b`, `! a` --
# the error is in the shell itself, and the shell ends with status 2. So:
#   ( echo $((1+)) ); echo after   -> after, st=2, shell st=0
#   echo $((1+)) | cat            -> after, shell st=0
#   echo $((1+)) & wait          -> after, shell st=0
#   x=$( echo $((1+)) )          -> after x=, st=2, shell st=0
#   echo $((1+)); echo after      -> no after, shell st=2
#   if echo $((1+)); then :; fi   -> no after, shell st=2
#   { echo $((1+)); } | cat      -> after (the brace group is a pipeline element)
# A parse error in a compound command that spans lines (an `if` whose body
# is still open, a function definition, an unclosed subshell) is fatal in
# dash too, even when a subshell contains it: dash has not run the unit yet.
# bssh parses the whole script first, so it is fatal at the first one.
# (Re-measured 2026-12-15 at HEAD with dash 0.5.12: bssh still exits 2 at
# the first one and dash still runs the rest; the later units after it
# disagree -- the subshell `$?` is 2 in dash, and a pipeline or background
# unit's error does not stop dash at all.)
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
# Fatal in both: the unit itself.
echo $(( 1 + )); echo "top st=$?"
