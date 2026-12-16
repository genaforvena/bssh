# A `return` in a function called from a trap body ends the trap body, not
# only the function: dash runs no statement after it, in the function or in
# the trap. bssh runs the rest of the function.
f() { return 9; echo func-after; }
trap 'f; echo trap-after' EXIT
echo body
