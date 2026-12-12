# A subshell runs its own EXIT trap at its own exit and takes its status, and
# it does not inherit the parent's trap. In `$( )` the trap's output goes to
# the terminal, not the captured value. bssh used to run no EXIT trap there.
( trap 'echo bye' EXIT )
echo after
( trap 'exit 4' EXIT )
echo "st=$?"
( trap 'false' EXIT; exit 5 )
echo "st=$?"
trap 'echo parent' EXIT
( trap 'echo sub' EXIT )
x=$( trap 'echo sub2' EXIT )
echo "[$x]"
y=$( trap 'echo bye2; exit 3' EXIT; echo in )
echo "y=$y st=$?"
