#!/bin/sh
# dash parses the whole arithmetic expression before evaluating any of it,
# so junk in the arm it does not take is still an error (exit 2), while a
# runtime error there is not. An arm that is not taken still expands words
# (`$(echo @)` errors, `${x:=5}` assigns) but does not expand a variable's
# value into an expression (`y` is 0, `$y` is parsed).
#
# Each error line runs in a subshell so the script goes on; stderr differs
# only in the shell's name prefix and is dropped.
(
	echo $(( 0 && 1/0 ))
	echo $(( 0 && 1%0 ))
	echo $(( 0 && 9223372036854775808 ))
	echo $(( 1 ? 1 : 1/0 ))
	y=1+2
	echo $(( 0 && y ))
	echo $(( 1 ? 2 : 3 ))
) 2>/dev/null
y=@
for e in '0 && @' '1 || @' '0 ? @ : 2' '1 ? 1 : @' '0 && $(echo @)' \
	'0 && $y' '0 && x+=1' '0 && 1 +'; do
	( eval "echo \$(( $e ))" ) 2>/dev/null
	echo "rc=$?"
done
z=
( echo $(( 0 && ${z:=5} )) ) 2>/dev/null
echo "z=$z"
