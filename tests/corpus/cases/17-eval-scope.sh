# eval, subshell scope and an EXIT trap behave as in sh.
x=outer
eval 'x=inner; echo "eval sees $x"'
echo "after eval $x"
( x=subshell; echo "in subshell $x" )
echo "after subshell $x"
trap 'echo "exit trap"' EXIT
echo end
