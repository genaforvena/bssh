#!/bin/sh
# `exit` and `return` take an optional '+' before the digits, and a negative
# only when it is all zeros ("-0", "-00" are 0), as dash does. Any other sign
# is "Illegal number" (2); "+300" still wraps to 44.
( exit +3 )
echo "plus rc=$?"
( exit +300 )
echo "plus-300 rc=$?"
( exit -0 )
echo "minus-zero rc=$?"
( exit -00 )
echo "minus-two-zeros rc=$?"
( exit -1; echo after ) 2>/dev/null
echo "minus-one done"
( exit +1x; echo after ) 2>/dev/null
echo "plus-non-number done"
( f() { return +3; }; f )
echo "return-plus rc=$?"
( f() { return -0; }; f )
echo "return-minus-zero rc=$?"
