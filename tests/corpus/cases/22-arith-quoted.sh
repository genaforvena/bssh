#!/bin/sh
# A quote in an arithmetic expression is a token dash never accepts: it
# starts no primary, so dash says `expecting primary` with no value yet,
# and after a value it wants an operator, worded by the innermost
# construct (`)` in parentheses, `:` in a true arm, else EOF). Each line
# runs in a subshell, as an arithmetic error ends the shell that runs it;
# the case checks that the error is fatal there and the script goes on.
( echo $(( '1' )) )
( echo $(( "1" + 2 )) )
( echo $(( 1 + '2' )) )
( echo $(( ( '1' ) )) )
( echo $(( '' )) )
( echo $(( 1'2' )) )
( echo $(( ( 1'2' ) )) )
( echo $(( 1 ? 2'2' : 3 )) )
( echo $(( 1 , '2' )) )
echo still here
