# local, readonly-ish variables and function return without explicit status.
f() { local x=1; y=2; echo "$x$y"; }
f
echo "f=$?"
g() { echo in; }
g >/dev/null
echo "g=$?"
