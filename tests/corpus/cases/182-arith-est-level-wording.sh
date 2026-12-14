#!/bin/sh
# Arithmetic errors after a comma or subscript: dash words them at the level
# est() was left at, the `)` inside parentheses or the next operator outside.
#   $(( 1 , @ ))       dash: expecting EOF: "1 , @ "
#   $(( (1 , @) ))     dash: expecting ')': "(1 , @) "
#   $(( x[1] + @ ))    dash: expecting EOF: "x[1] + @ "
#   $(( (1 , 2) + @ )) dash: expecting ')': "(1 , 2) + @ "
#   $(( @ , 1 ))       dash: expecting primary: " @ , 1 " (a comma after no
#                      value does not move est())
# Each exits 2 under dash, so run them one at a time.
echo $(( 1 , @ ))
echo $(( (1 , @) ))
echo $(( x[1] + @ ))
echo $(( (1 , 2) + @ ))
echo $(( @ , 1 ))
