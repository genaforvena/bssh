#!/bin/sh
# A parse error in $(( )) inside a subshell is fatal in bssh but not in dash,
# found by breaker 2026-12-12 on 045c85d (dash 0.5.12).
#
#   dash: arithmetic expression: expecting primary: "1+"   st=2, `after` runs
#   bssh: bssh:1:12: `+` must be followed by an expression   st=2, no `after`
#
# The same holds for the float literal `1.5`, which bssh words as
# "floating point arithmetic is a zsh feature". A runtime error, `1/0`, is
# not fatal in either shell (`st=2 after`), so the difference is the parse
# error only. At top level dash is fatal too, so both agree there.
( echo $((1+)) )
echo st=$? after
( echo $((1.5)) )
echo st=$? after
( echo $((1/0)) )
echo st=$? after
