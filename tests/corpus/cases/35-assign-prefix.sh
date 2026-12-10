# An assignment prefix before a regular builtin or command does not persist.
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
