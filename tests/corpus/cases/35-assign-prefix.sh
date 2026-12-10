# An assignment prefix before a special builtin persists; before a regular
# builtin it does not. `!` and assignment status feed $?.
x=old
x=new :
echo "colon: $x"
x=old
x=new echo "echo sees: $x"
echo "after: $x"
false
echo "status: $?"
! false
echo "not-false: $?"
! true
echo "not-true: $?"
x=$(exit 3)
echo "assign-status: $?"
