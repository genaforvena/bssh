# Positional parameters are per function; shift there leaves the caller's
# alone. Recursion, and unset inside a function, affect only what sh says.
fact() { if [ "$1" -le 1 ]; then echo 1; else echo $(( $1 * $(fact $(( $1 - 1 )) ) )); fi; }
fact 5
g() { shift; echo "g: $# $1"; }
set -- a b c
g 1 2 3
echo "main: $# $1"
h() { unset z; }
z=1
h
echo "z=${z-unset}"
# a function's return sets its status.
k() { return 4; }
k || echo "k=$?"
