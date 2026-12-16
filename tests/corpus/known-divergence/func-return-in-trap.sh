# A `return` in a function called from a trap body ends the function, not
# only the trap: dash runs no statement after it in the function, and the
# trap continues. bssh runs the rest of the function, and the trap then sees
# status 0 instead of the return's.
f() { return 9; echo func-after; }
trap 'f; echo "trap-after $?"' EXIT
echo body
