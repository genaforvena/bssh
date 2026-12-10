# Redirections apply left to right; 2>&1 depends on where it sits.
f() { echo out; echo err >&2; }
f > o1 2>&1
cat o1
f 2>&1 > o2
cat o2
{ echo one; echo two >&2; } 2> e1 1> o3
cat o3
cat e1
echo x > both 2>&1
echo y >> both
cat both
exec 5> kept
echo to-five >&5
exec 5>&-
cat kept
