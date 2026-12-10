# A failing command in a subshell, an if, and an and-or list: statuses kept.
(exit 5); echo "sub=$?"
if false; then echo no; else echo "else=$?"; fi
false || echo "or=$?"
true && echo "and=$?"
{ false; echo "group=$?"; }
